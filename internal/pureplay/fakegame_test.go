// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package pureplay

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"sync"
	"testing"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

// fakeGame speaks enough of Pureplay's Accessory API to test against, following
// docs/protocol.md. It keeps one connection.
type fakeGame struct {
	mu       sync.Mutex
	conn     net.Conn
	seq      int
	token    string
	prompts  int
	refuse   int // close code to answer pairing with
	paired   bool
	shot     int
	ready    bool
	active   int
	club     map[int]string
	commands []string // clubIds asked for
	bag      []phrases.Club
}

var testBag = []phrases.Club{
	{ID: "d", Type: "Driver", Name: "Driver"}, {ID: "4w", Type: "Wood4", Name: "4 Wood"}, {ID: "6", Type: "Iron6", Name: "6 Iron"}, {ID: "7", Type: "Iron7", Name: "7 Iron"},
	{ID: "8", Type: "Iron8", Name: "8 Iron"}, {ID: "9", Type: "Iron9", Name: "9 Iron"}, {ID: "pw", Type: "PitchingWedge", Name: "Pitching Wedge"},
	{ID: "sw", Type: "SandWedge", Name: "Sand Wedge"}, {ID: "p", Type: "Putter", Name: "Putter"},
}

func newFakeGame() *fakeGame {
	return &fakeGame{active: 1, club: map[int]string{1: "d", 2: "d"}, bag: testBag}
}

func (g *fakeGame) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Sec-WebSocket-Protocol") != "binary" {
		http.Error(w, "ask for the binary subprotocol", http.StatusBadRequest)
		return
	}
	conn, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		panic(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Protocol: binary\r\nSec-WebSocket-Accept: %s\r\n\r\n", wsAccept(r.Header.Get("Sec-WebSocket-Key")))
	g.mu.Lock()
	g.conn, g.seq, g.paired = conn, 0, false
	g.write(wsPing, []byte("hi")) // the client must answer pings and carry on
	g.send(map[string]any{"type": "hello", "data": map[string]any{"protocol": "ppaccessory", "version": 1}})
	g.mu.Unlock()
	for {
		op, body, err := readClientFrame(rw.Reader)
		if err != nil {
			return
		}
		if op != wsText {
			continue
		}
		var m struct {
			Type, ID, Command string
			Data              struct {
				Token    *string
				ClubID   string
				PlayerID int
				DeltaDeg float64
			}
		}
		if err := json.Unmarshal(body, &m); err != nil {
			panic(err)
		}
		g.mu.Lock()
		switch m.Type {
		case "pair":
			if g.refuse != 0 {
				g.send(map[string]any{"type": "response", "id": m.ID, "ok": false, "error": map[string]any{"code": "forbidden_scope"}})
				g.write(wsClose, binary.BigEndian.AppendUint16(nil, uint16(g.refuse)))
				g.mu.Unlock()
				return
			}
			if m.Data.Token == nil || *m.Data.Token != g.token {
				g.prompts++
				g.token = "PPA-1"
				g.send(map[string]any{"type": "pairing.pending", "data": map[string]any{"expiresInSec": 60}})
			}
			g.paired = true
			g.send(map[string]any{"type": "paired", "data": map[string]any{"token": g.token, "scopes": []string{"read", "control"}}})
		case "subscribe":
			g.send(map[string]any{"type": "response", "id": m.ID, "ok": true, "data": map[string]any{}})
			g.snapshot()
		case "state.get":
			g.snapshot()
		case "command":
			if m.Command != "club.set" {
				g.commands = append(g.commands, fmt.Sprintf("%s %.2f", m.Command, m.Data.DeltaDeg))
				g.send(map[string]any{"type": "response", "id": m.ID, "ok": g.ready, "data": map[string]any{"playerId": g.active, "deltaDeg": m.Data.DeltaDeg}})
				break
			}
			g.commands = append(g.commands, m.Data.ClubID)
			if !g.ready || m.Data.PlayerID != g.active {
				g.send(map[string]any{"type": "response", "id": m.ID, "ok": false, "error": map[string]any{"code": "not_ready"}})
				break
			}
			old := g.club[g.active]
			g.club[g.active] = m.Data.ClubID
			g.event("player.club_changed", map[string]any{"playerId": g.active, "previousClubId": old, "currentClubId": m.Data.ClubID, "reason": "api_command"})
			g.send(map[string]any{"type": "response", "id": m.ID, "ok": true, "data": map[string]any{"playerId": g.active, "clubId": m.Data.ClubID}})
		}
		g.mu.Unlock()
	}
}

func readClientFrame(r *bufio.Reader) (op byte, body []byte, err error) {
	head := make([]byte, 2)
	if _, err = io.ReadFull(r, head); err != nil {
		return
	}
	if head[1]&0x80 == 0 {
		return 0, nil, fmt.Errorf("client frame is not masked")
	}
	size := int(head[1] & 0x7f)
	if size == 126 {
		ext := make([]byte, 2)
		io.ReadFull(r, ext)
		size = int(binary.BigEndian.Uint16(ext))
	}
	mask := make([]byte, 4)
	io.ReadFull(r, mask)
	body = make([]byte, size)
	_, err = io.ReadFull(r, body)
	for i := range body {
		body[i] ^= mask[i%4]
	}
	return head[0] & 0x0f, body, err
}

func (g *fakeGame) write(op byte, body []byte) {
	if g.conn == nil {
		return
	}
	frame := []byte{0x80 | op}
	if len(body) < 126 {
		frame = append(frame, byte(len(body)))
	} else {
		frame = binary.BigEndian.AppendUint16(append(frame, 126), uint16(len(body)))
	}
	g.conn.Write(append(frame, body...))
}

func (g *fakeGame) send(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	g.write(wsBinary, data)
}

func (g *fakeGame) event(name string, data any) {
	if g.paired {
		g.seq++
		g.send(map[string]any{"type": "event", "event": name, "seq": g.seq, "data": data})
	}
}

func (g *fakeGame) readiness() map[string]any {
	r := map[string]any{"shotId": nil, "playerId": g.active, "ready": g.ready, "controllable": g.ready, "allowedCommands": []string{}, "blockers": []string{}}
	if g.shot > 0 {
		r["shotId"] = fmt.Sprint("shot-", g.shot)
	}
	if g.ready {
		r["allowedCommands"] = []string{"aim.nudge", "aim.reset", "club.reset", "club.set", "club.reset"}
	} else {
		r["blockers"] = []string{"shot_in_progress"}
	}
	return r
}

func (g *fakeGame) snapshot() {
	if g.shot == 0 {
		g.event("state.snapshot", map[string]any{"turn": nil, "players": []any{}, "readiness": map[string]any{"shotId": nil, "playerId": nil, "blockers": []string{"not_in_play"}}})
		return
	}
	player := func(id int, name string, bag any) map[string]any {
		return map[string]any{"playerId": id, "profileId": fmt.Sprint("local-", id), "name": name, "isLocal": bag != nil, "clubId": g.club[id], "bag": bag}
	}
	g.event("state.snapshot", map[string]any{"turn": map[string]any{"activeShooterId": g.active},
		"players": []any{player(1, "Dimitri", g.bag), player(2, "Guest", nil)}, "readiness": g.readiness()})
}

// The moves below are what happens in the game.

func (g *fakeGame) newShot(player int, suggested string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	first := g.shot == 0
	g.shot++
	g.active, g.ready = player, false
	if first {
		g.event("match.started", map[string]any{})
	}
	g.club[player] = suggested
	g.event("shot.initialized", map[string]any{"shotId": fmt.Sprint("shot-", g.shot), "playerId": player, "clubId": suggested, "distanceToHoleM": 137.16})
	g.event("player.club_changed", map[string]any{"playerId": player, "currentClubId": suggested, "reason": "auto"})
	g.ready = true
	g.event("shot.ready_changed", g.readiness())
}

func (g *fakeGame) hit() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.ready = false
	g.event("shot.launched", map[string]any{"playerId": g.active})
	g.event("shot.ready_changed", g.readiness())
}

func (g *fakeGame) choose(club string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.club[g.active] = club
	g.event("player.club_changed", map[string]any{"playerId": g.active, "currentClubId": club, "reason": "user_selected"})
}

func (g *fakeGame) current() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.club[1]
}

// TestServeFakeGame runs the fake for trying the app without Pureplay:
//
//	FAKE_GAME=127.0.0.1:9770 go test -run ServeFakeGame -timeout 0 .
//
// Then steer it with /shot?player=1&club=8, /hit and /choose?club=9.
func TestServeFakeGame(t *testing.T) {
	addr := os.Getenv("FAKE_GAME")
	if addr == "" {
		t.Skip("set FAKE_GAME to an address to run it")
	}
	g := newFakeGame()
	mux := http.NewServeMux()
	mux.Handle("/", g)
	do := func(f func(url.Values)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { f(r.URL.Query()); fmt.Fprintln(w, g.current()) }
	}
	mux.HandleFunc("/shot", do(func(q url.Values) {
		player := 1
		if q.Get("player") == "2" {
			player = 2
		}
		g.newShot(player, q.Get("club"))
	}))
	mux.HandleFunc("/hit", do(func(url.Values) { g.hit() }))
	mux.HandleFunc("/choose", do(func(q url.Values) { g.choose(q.Get("club")) }))
	mux.HandleFunc("/current", do(func(url.Values) {}))
	t.Fatal(http.ListenAndServe(addr, mux))
}
