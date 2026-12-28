// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package fakes has stand-ins for what the app works with, which the tests of more than one package use.
package fakes

import (
	"bufio"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // The WebSocket protocol asks for it.
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

const (
	opText, opBinary, opClose, opPing = 1, 2, 8, 9

	clubChanged = "player.club_changed"

	keyType        = "type"
	keyData        = "data"
	keyReason      = "reason"
	keyPlayer      = "playerId"
	keyClub        = "clubId"
	keyCurrentClub = "currentClubId"
	keyShot        = "shotId"
	keyPlaying     = "matchActive"
)

type object = map[string]any

// Game speaks enough of Pureplay's Accessory API to test against, following its
// docs/protocol.md. It keeps one connection.
type Game struct {
	mu       sync.Mutex
	conn     net.Conn
	seq      int
	token    string // given out by the last approval
	prompts  int
	refuse   uint16 // close code to answer pairing with
	mute     bool   // leave commands unanswered
	paired   bool
	shot     int
	hasEnded bool // the round is over
	ready    bool
	active   int
	club     map[int]string
	commands []string
	bag      []phrases.Club
}

// NewGame is a game that has not started a round. Player 1 is on this PC and player 2 is not.
func NewGame() *Game {
	return &Game{active: 1, club: map[int]string{1: "d", 2: "d"}, bag: []phrases.Club{
		{ID: "d", Type: "Driver", Name: "Driver"},
		{ID: "4w", Type: "Wood4", Name: "4 Wood"},
		{ID: "6", Type: "Iron6", Name: "6 Iron"},
		{ID: "7", Type: "Iron7", Name: "7 Iron"},
		{ID: "8", Type: "Iron8", Name: "8 Iron"},
		{ID: "9", Type: "Iron9", Name: "9 Iron"},
		{ID: "pw", Type: "PitchingWedge", Name: "Pitching Wedge"},
		{ID: "sw", Type: "SandWedge", Name: "Sand Wedge"},
		{ID: "p", Type: "Putter", Name: "Putter"},
	}}
}

// ServeGame starts a game until the test ends, and gives its address.
func ServeGame(tb testing.TB) (g *Game, addr string) {
	tb.Helper()
	g = NewGame()
	server := httptest.NewServer(g)
	tb.Cleanup(func() { g.Disconnect(); server.Close() })
	return g, server.Listener.Addr().String()
}

// request is anything the app sends.
type request struct {
	Type, ID, Command string
	Data              struct {
		Token    *string
		ClubID   string
		PlayerID int
		DeltaDeg float64
	}
}

func (g *Game) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Sec-WebSocket-Protocol") != "binary" {
		http.Error(w, "ask for the binary subprotocol", http.StatusBadRequest)
		return
	}
	conn, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer g.hangUp(conn)
	if err := acceptWebSocket(conn, r.Header.Get("Sec-WebSocket-Key")); err != nil {
		return
	}
	g.greet(conn)
	if !g.answerAll(rw.Reader) {
		return
	}
	// Wait for the client to close too. Otherwise Windows can drop the last messages to it.
	if conn.SetReadDeadline(time.Now().Add(time.Second)) == nil {
		_, _ = io.Copy(io.Discard, rw)
	}
}

func acceptWebSocket(conn net.Conn, key string) error {
	//nolint:gosec // The WebSocket protocol asks for SHA-1, and it protects nothing here.
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	_, err := fmt.Fprintf(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
		"Sec-WebSocket-Protocol: binary\r\nSec-WebSocket-Accept: %s\r\n\r\n",
		base64.StdEncoding.EncodeToString(sum[:]))
	return err
}

// greet makes this the connection that the game uses.
func (g *Game) greet(conn net.Conn) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.conn, g.seq, g.paired = conn, 0, false
	g.write(opPing, []byte("hi")) // the client must answer pings and carry on
	g.send(object{keyType: "hello", keyData: object{"protocol": "ppaccessory", "version": 1}})
}

func (g *Game) hangUp(conn net.Conn) {
	_ = conn.Close()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.conn == conn {
		g.conn = nil
	}
}

// answerAll returns true when the game ended the connection, and false when the client did.
func (g *Game) answerAll(r *bufio.Reader) bool {
	for {
		op, body, err := readClientFrame(r)
		if err != nil {
			return false
		}
		if op != opText {
			continue
		}
		var m request
		if err := json.Unmarshal(body, &m); err != nil {
			log.Printf("fake game: unreadable message: %v", err)
			return false
		}
		if !g.answer(&m) {
			return true
		}
	}
}

// answer returns false when the connection is over.
func (g *Game) answer(m *request) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	switch m.Type {
	case "pair":
		return g.pair(m)
	case "subscribe":
		g.respond(m, true, object{})
		g.snapshot()
	case "state.get":
		g.snapshot()
	case "command":
		g.command(m)
	}
	return true
}

func (g *Game) pair(m *request) bool {
	if g.refuse != 0 {
		g.fail(m, "forbidden_scope")
		g.write(opClose, binary.BigEndian.AppendUint16(nil, g.refuse))
		return false
	}
	if m.Data.Token == nil || *m.Data.Token != g.token {
		g.prompts++
		g.token = "PPA-" + rand.Text() // no two games give the same one
		g.send(object{keyType: "pairing.pending", keyData: object{"expiresInSec": 60}})
	}
	g.paired = true
	g.send(object{keyType: "paired", keyData: object{"token": g.token, "scopes": []string{"read", "control"}}})
	return true
}

func (g *Game) command(m *request) {
	if g.mute {
		return
	}
	if m.Command != "club.set" {
		g.commands = append(g.commands, fmt.Sprintf("%s %.2f", m.Command, m.Data.DeltaDeg))
		g.respond(m, g.ready, object{keyPlayer: g.active, "deltaDeg": m.Data.DeltaDeg})
		return
	}
	g.commands = append(g.commands, m.Data.ClubID)
	if !g.ready || m.Data.PlayerID != g.active {
		g.fail(m, "not_ready")
		return
	}
	old := g.club[g.active]
	g.club[g.active] = m.Data.ClubID
	g.event(clubChanged, object{
		keyPlayer: g.active, "previousClubId": old, keyCurrentClub: m.Data.ClubID, keyReason: "api_command",
	})
	g.respond(m, true, object{keyPlayer: g.active, keyClub: m.Data.ClubID})
}

func readClientFrame(r *bufio.Reader) (op byte, body []byte, err error) {
	var head [2]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return 0, nil, err
	}
	if head[1]&0x80 == 0 {
		return 0, nil, errors.New("client frame is not masked")
	}
	size := int(head[1] & 0x7f)
	if size == 126 {
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}
		size = int(binary.BigEndian.Uint16(ext[:]))
	}
	var mask [4]byte
	if _, err := io.ReadFull(r, mask[:]); err != nil {
		return 0, nil, err
	}
	body = make([]byte, size)
	_, err = io.ReadFull(r, body)
	for i := range body {
		body[i] ^= mask[i%4]
	}
	return head[0] & 0x0f, body, err
}

func (g *Game) write(op byte, body []byte) {
	if g.conn == nil {
		return
	}
	frame := []byte{0x80 | op}
	if n := len(body); n < 126 {
		frame = append(frame, byte(n))
	} else {
		frame = binary.BigEndian.AppendUint16(append(frame, 126), uint16(n)) //nolint:gosec // Its messages are short.
	}
	_, _ = g.conn.Write(append(frame, body...)) // the reader notices a lost connection
}

func (g *Game) send(v object) {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err) // a mistake in this file
	}
	g.write(opBinary, data)
}

func (g *Game) respond(m *request, ok bool, data object) {
	g.send(object{keyType: "response", "id": m.ID, "ok": ok, keyData: data})
}

func (g *Game) fail(m *request, code string) {
	g.send(object{keyType: "response", "id": m.ID, "ok": false, "error": object{"code": code}})
}

func (g *Game) event(name string, data object) {
	if g.paired {
		g.seq++
		g.send(object{keyType: "event", "event": name, "seq": g.seq, keyData: data})
	}
}

func (g *Game) readiness() object {
	r := object{
		keyShot: nil, keyPlayer: g.active, "ready": g.ready, "controllable": g.ready,
		"allowedCommands": []string{}, "blockers": []string{},
	}
	if g.shot > 0 {
		r[keyShot] = fmt.Sprint("shot-", g.shot)
	}
	if g.ready {
		r["allowedCommands"] = []string{"aim.nudge", "aim.reset", "club.reset", "club.set"}
	} else {
		r["blockers"] = []string{"shot_in_progress"}
	}
	return r
}

func (g *Game) snapshot() {
	if g.shot == 0 {
		g.event("state.snapshot", object{
			"session": object{keyPlaying: false}, "turn": nil, "players": []any{},
			"readiness": object{keyShot: nil, keyPlayer: nil, "blockers": []string{"not_in_play"}},
		})
		return
	}
	player := func(id int, name string, bag any) object {
		return object{
			keyPlayer: id, "profileId": fmt.Sprint("local-", id), "name": name, "isLocal": bag != nil,
			keyClub: g.club[id], "bag": bag,
		}
	}
	g.event("state.snapshot", object{
		"session": object{keyPlaying: !g.hasEnded}, "turn": object{"activeShooterId": g.active},
		"players": []any{player(1, "Dimitri", g.bag), player(2, "Guest", nil)}, "readiness": g.readiness(),
	})
}

// The moves below are what happens in the game.

// NewShot sets up the next shot for a player, on the club that Pureplay suggests.
func (g *Game) NewShot(player int, suggested string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	first := g.shot == 0 || g.hasEnded
	g.hasEnded = false
	g.shot++
	g.active, g.ready = player, false
	if first {
		g.event("match.started", object{})
	}
	g.club[player] = suggested
	g.event("shot.initialized", object{
		keyShot: fmt.Sprint("shot-", g.shot), keyPlayer: player, keyClub: suggested, "distanceToHoleM": 137.16,
	})
	g.event(clubChanged, object{keyPlayer: player, keyCurrentClub: suggested, keyReason: "auto"})
	g.ready = true
	g.event("shot.ready_changed", g.readiness())
}

// Hit is the ball being hit.
func (g *Game) Hit() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.ready = false
	g.event("shot.launched", object{keyPlayer: g.active})
	g.event("shot.ready_changed", g.readiness())
}

// End is the round being over, with its results showing.
func (g *Game) End() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.hasEnded, g.ready = true, false
	g.event("match.ended", object{})
}

// Choose is the player picking a club by hand.
func (g *Game) Choose(club string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.club[g.active] = club
	g.event(clubChanged, object{keyPlayer: g.active, keyCurrentClub: club, keyReason: "user_selected"})
}

// Refuse makes the game turn down every pairing with this close code, or accept again with 0.
func (g *Game) Refuse(code uint16) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.refuse = code
}

// Mute makes the game stop answering commands, and doing them.
func (g *Game) Mute() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.mute = true
}

// Disconnect drops the connection.
func (g *Game) Disconnect() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.conn != nil {
		_ = g.conn.Close()
	}
}

// Connected is whether the app has a connection open.
func (g *Game) Connected() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.conn != nil
}

// Current is the club player 1 is on.
func (g *Game) Current() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.club[1]
}

// Commands lists what the app sent: a clubId, or a command and its angle.
func (g *Game) Commands() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.commands)
}

// Prompts is how often the player was asked to approve the app.
func (g *Game) Prompts() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.prompts
}
