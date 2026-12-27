// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dkoshkin/simcaddie/internal/pureplay"
	"github.com/dkoshkin/simcaddie/internal/pureplay/pureplaytest"
)

func play(t *testing.T) (*App, *pureplaytest.Game) {
	t.Helper()
	g, addr := serveGame(t)
	a, _ := newTestApp(t)
	setAddress(t, a, addr)
	runGame(t, a)
	connected(t, a)
	return a, g
}

// serveGame starts a fake game and gives its address.
func serveGame(t *testing.T) (g *pureplaytest.Game, addr string) {
	t.Helper()
	g = pureplaytest.New()
	server := httptest.NewServer(g)
	t.Cleanup(func() { g.Disconnect(); server.Close() })
	return g, server.Listener.Addr().String()
}

// setAddress is the player saving an address on the page.
func setAddress(t *testing.T, a *App, addr string) {
	t.Helper()
	if err := a.act(&action{Do: doPureplay, Name: addr}); err != nil {
		t.Fatal(err)
	}
}

// runGame keeps the app connected until the test ends, or until stop is called.
func runGame(t *testing.T, a *App) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { a.runGame(ctx); close(done) }()
	stop = func() { cancel(); <-done }
	t.Cleanup(stop)
	return stop
}

func connected(t *testing.T, a *App) {
	t.Helper()
	until(t, "connected", func() bool { return a.view().Pureplay.Link == linkConnected })
}

// ready waits until Pureplay accepts commands.
func ready(t *testing.T, a *App) {
	t.Helper()
	until(t, "ready", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return len(a.game.allowed) > 0 && a.active() != nil
	})
}

func lastSent(g *pureplaytest.Game) string {
	commands := g.Commands()
	return commands[len(commands)-1]
}

func TestRound(t *testing.T) {
	a, g := play(t)
	g.NewShot(1, "d")
	ready(t, a)

	a.say(saySevenIron)
	until(t, "7 iron", func() bool { return g.Current() == "7" && a.last().State == stateDone })

	// Changing your mind, by voice and then in Pureplay.
	a.say("jupiter eight iron")
	until(t, "8 iron", func() bool { return g.Current() == "8" })
	g.Choose("9")
	time.Sleep(50 * time.Millisecond)
	if g.Current() != "9" {
		t.Fatal("fought the player's own choice")
	}

	// Asked for while the ball is in the air: it is for the next shot.
	g.Hit()
	time.Sleep(20 * time.Millisecond)
	a.say("jupiter sand wedge")
	if e := a.last(); e.State != stateWaiting {
		t.Fatalf("%+v", e)
	}
	g.NewShot(1, "8")
	until(t, "sand wedge on the next shot", func() bool { return g.Current() == "sw" })

	// And it does not carry over to the one after.
	g.Hit()
	g.NewShot(1, "p")
	time.Sleep(60 * time.Millisecond)
	if g.Current() != "p" {
		t.Fatalf("got %s", g.Current())
	}

	a.say("jupiter five hybrid")
	if e := a.last(); e.State != stateFailed || !strings.Contains(e.Result, "no 5 Hybrid") {
		t.Fatalf("%+v", e)
	}
	// 137.16 m is 150 yards. Each amount has to come out different, and the right way.
	for _, x := range []struct {
		say    string
		sent   float64
		result string
	}{
		{"aim a little left", -0.76, "2 yards left"},
		{"aim left", -1.91, "5 yards left"},
		{"aim right ten yards", 3.81, "10 yards right"},
		{"aim ten yards right", 3.81, "10 yards right"},
		{"aim left ten feet", -1.27, "10 feet left"},
		{"move six feet left", -0.76, "6 feet left"},
		{"aim right one foot", 0.13, "1 foot right"},
		{"aim right thirty feet", 3.81, "30 feet right"},
	} {
		a.say("jupiter " + x.say)
		until(t, x.say, func() bool { return a.last().State == stateDone })
		sent := lastSent(g)
		if sent != fmt.Sprintf("aim.nudge %.2f", x.sent) ||
			!strings.Contains(a.last().Result, x.result+", for a target 150 yards away") {
			t.Fatalf("%s: sent %q, said %q", x.say, sent, a.last().Result)
		}
	}
}

func TestResets(t *testing.T) {
	a, g := play(t)
	g.NewShot(1, "d")
	ready(t, a)
	for say, sent := range map[string]string{"reset aim": "aim.reset 0.00", "suggested club": "club.reset 0.00"} {
		a.say("jupiter " + say)
		until(t, say, func() bool { return a.last().State == stateDone })
		if got := lastSent(g); got != sent {
			t.Errorf("sent %q", got)
		}
	}
}

func TestAimDistance(t *testing.T) {
	at := func(m float64) *float64 { return &m }
	for want, p := range map[float64]pureplay.Player{
		usualAim:   {},
		100:        {Distance: at(91.44)},
		longestAim: {Distance: at(480)}, // a par 5 tee
		200:        {Distance: at(480), Ball: []float64{0, 0, 0}, Aim: []float64{0, 182.88, 3}},
	} {
		if got := aimYards(&p, nil); got < want-0.01 || got > want+0.01 {
			t.Errorf("got %v, want %v", got, want)
		}
	}
	seven := "7"
	carry := map[string]int{"7": 140}
	for want, d := range map[float64]*float64{140: at(480), 100: at(91.44)} { // a layup, and in reach
		p := pureplay.Player{Distance: d, ClubID: &seven}
		if got := aimYards(&p, carry); got < want-0.01 || got > want+0.01 {
			t.Errorf("with a carry: got %v, want %v", got, want)
		}
	}
}

func TestDisconnectAnswersEverything(t *testing.T) {
	a, g := play(t)
	a.say(saySevenIron) // no shot yet
	g.Disconnect()
	until(t, "told about it", func() bool { return strings.Contains(a.last().Result, "disconnected") })
}

func TestStatusShowsTheGame(t *testing.T) {
	a, g := play(t)
	g.NewShot(1, "d")
	ready(t, a)
	s := a.view()
	if s.Player != "Dimitri" || s.Club != driver || !s.Pureplay.OK || len(s.Clubs) != 9 || len(s.Carry) != 8 {
		t.Errorf("%+v", s)
	}
	if want := (carryView{ID: "7", Type: "Iron7", Name: sevenIron, Owner: s.Player}); !slices.Contains(s.Carry, want) {
		t.Errorf("no %+v in %+v", want, s.Carry)
	}
}

func TestOtherPlayersTurn(t *testing.T) {
	a, g := play(t)
	g.NewShot(1, "d")
	ready(t, a)
	g.Hit()
	g.NewShot(2, "d") // on another PC
	until(t, "their turn", func() bool { return a.view().Player == "" })
	before := len(g.Commands())
	a.say("jupiter aim left")
	if e := a.last(); e.State != stateFailed || !strings.Contains(e.Result, "cannot do that right now") {
		t.Errorf("%+v", e)
	}
	a.say(saySevenIron)
	if e := a.last(); e.State != stateWaiting {
		t.Errorf("%+v", e)
	}
	if len(g.Commands()) != before {
		t.Errorf("sent %v on another player's turn", g.Commands()[before:])
	}
	g.Hit() // it was not your shot, so your club is still for your next one
	g.NewShot(1, "d")
	until(t, "7 iron on your own shot", func() bool { return g.Current() == "7" && a.last().State == stateDone })
}

func TestForgetsAClubAfterAWhile(t *testing.T) {
	a, _ := play(t)
	a.say(saySevenIron) // no shot yet
	a.tick(time.Now().Add(wantFor + time.Second))
	if e := a.last(); e.State != stateFailed || !strings.Contains(e.Result, "within a minute") {
		t.Errorf("%+v", e)
	}
}

func TestNoAnswerFromPureplay(t *testing.T) {
	a, g := play(t)
	g.NewShot(1, "d")
	ready(t, a)
	g.Mute()
	a.say("jupiter aim left")
	a.tick(time.Now())
	if e := a.last(); e.State != stateWaiting {
		t.Fatalf("gave up at once: %+v", e)
	}
	a.tick(time.Now().Add(replyWithin + time.Second))
	if e := a.last(); e.State != stateFailed || e.Result != "Pureplay did not answer." {
		t.Errorf("%+v", e)
	}
	if len(a.pending) != 0 {
		t.Error("still waiting for the answer")
	}
}

func TestNewCommandReplacesAWaitingOne(t *testing.T) {
	a, _ := play(t)
	a.say(saySevenIron)
	a.say("jupiter eight iron")
	if h := a.view().History; h[0].State != stateWaiting || h[1].Result != "Replaced by your next command." {
		t.Errorf("%+v", h)
	}
	a.say("jupiter suggested club")
	if h := a.view().History; h[1].State != stateFailed || h[1].Result != "Replaced by your next command." {
		t.Errorf("%+v", h)
	}
}

func TestReadOnly(t *testing.T) {
	a, _ := newTestApp(t)
	h := a.handler
	h.Connected("token", false)
	for _, said := range []string{saySevenIron, "jupiter aim left"} {
		a.say(said)
		if e := a.last(); e.State != stateFailed || !strings.Contains(e.Result, "only lets simcaddie read") {
			t.Errorf("%s: %+v", said, e)
		}
	}
	if s := a.view().Pureplay; s.OK || s.Text != "Connected, read only" {
		t.Errorf("%+v", s)
	}
}

// TestApproval goes through what the page has to tell the player to do.
func TestApproval(t *testing.T) {
	a, _ := newTestApp(t)
	h := a.handler
	is := func(link linkState) {
		t.Helper()
		if got := a.view().Pureplay.Link; got != link {
			t.Errorf("got %q, want %q", got, link)
		}
	}
	is(linkSearching)
	h.Approving()
	is(linkApprove)
	h.Connected("token", true)
	is(linkConnected)
	if again, err := New(&a.opts); err != nil || again.cfg.Token != "token" {
		t.Errorf("did not keep the token: %v", err)
	}
	h.Disconnected(pureplay.Disconnect{})
	is(linkSearching)
	h.Disconnected(pureplay.Disconnect{Refused: true, TokenRevoked: true})
	is(linkRefused)
	if a.cfg.Token != "" {
		t.Error("kept a token that Pureplay no longer takes")
	}
}
