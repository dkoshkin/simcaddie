// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package pureplay_test

import (
	"testing"
	"time"

	"github.com/dkoshkin/simcaddie/internal/pureplay"
	"github.com/dkoshkin/simcaddie/test/fakes"
	"github.com/dkoshkin/simcaddie/test/helpers"
)

type (
	approving    struct{}
	disconnected pureplay.Disconnect
	connected    struct {
		token   string
		control bool
	}
	reply struct {
		id string
		ok bool
	}
)

// recorder passes everything the client says to the test.
type recorder chan any

func (r recorder) Approving()                             { r <- approving{} }
func (r recorder) Connected(token string, control bool)   { r <- connected{token, control} }
func (r recorder) Event(e pureplay.Event)                 { r <- e }
func (r recorder) Reply(id string, answer pureplay.Reply) { r <- reply{id, answer.OK} }
func (r recorder) Disconnected(why pureplay.Disconnect)   { r <- disconnected(why) }

// next skips to the next call of one kind.
func next[T any](t *testing.T, r recorder) T {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case got := <-r:
			if v, ok := got.(T); ok {
				return v
			}
		case <-timeout:
			t.Fatalf("never got a %T", *new(T))
		}
	}
}

// start connects a client to a game, which refuses it with a close code unless that is 0.
func start(t *testing.T, refuse uint16, token string) (*fakes.Game, *pureplay.Client, recorder) {
	t.Helper()
	g, addr := fakes.ServeGame(t)
	g.Refuse(refuse)
	r := make(recorder, 1000)
	c := pureplay.NewClient(addr, "test", token, r)
	helpers.Background(t, c.Run)
	return g, c, r
}

func TestConnect(t *testing.T) {
	t.Parallel()
	g, c, r := start(t, 0, "")
	next[approving](t, r)
	first := next[connected](t, r)
	if first.token == "" || !first.control {
		t.Fatalf("%+v", first)
	}
	next[*pureplay.Snapshot](t, r) // no round yet

	g.NewShot(1, "d")
	if s := next[*pureplay.ShotStarted](t, r); s.ShotID != "shot-1" || s.PlayerID != 1 || *s.ClubID != "d" {
		t.Errorf("%+v", s)
	}
	if ready := next[*pureplay.Readiness](t, r); !ready.Controllable || len(ready.AllowedCommands) == 0 {
		t.Errorf("%+v", ready)
	}
	// The round starting makes the client ask for everything again.
	s := next[*pureplay.Snapshot](t, r)
	if s.Active != 1 || len(s.Players) != 2 || s.Players[0].Club().Name != "Driver" || s.Players[1].Bag != nil {
		t.Errorf("%+v", s)
	}

	c.Send("a", pureplay.SetClub, map[string]any{"clubId": "7", "playerId": 1})
	if e := next[*pureplay.ClubChanged](t, r); *e.ClubID != "7" || e.ByHand() {
		t.Errorf("%+v", e)
	}
	if got := next[reply](t, r); got != (reply{"a", true}) {
		t.Errorf("%+v", got)
	}
	g.Choose("9")
	if e := next[*pureplay.ClubChanged](t, r); *e.ClubID != "9" || !e.ByHand() {
		t.Errorf("%+v", e)
	}
	g.Hit()
	next[*pureplay.ShotLaunched](t, r)
	c.Send("b", pureplay.SetClub, map[string]any{"clubId": "8", "playerId": 1})
	if got := next[reply](t, r); got != (reply{"b", false}) {
		t.Errorf("%+v", got)
	}

	// The token means that the player is not asked again.
	g.Disconnect()
	if why := next[disconnected](t, r); why != (disconnected{}) {
		t.Errorf("%+v", why)
	}
	if again := next[connected](t, r); again != first || g.Prompts() != 1 {
		t.Errorf("%+v after %d prompts", again, g.Prompts())
	}
}

func TestRefused(t *testing.T) {
	t.Parallel()
	g, c, r := start(t, 4403, "")
	if why := next[disconnected](t, r); why != (disconnected{Refused: true}) {
		t.Fatalf("%+v", why)
	}
	// It must not put up prompt after prompt, so it waits to be told.
	g.Refuse(0)
	select {
	case got := <-r:
		t.Fatalf("tried again by itself: %+v", got)
	case <-time.After(1500 * time.Millisecond): // longer than the first retry
	}
	c.Reconnect()
	next[connected](t, r)
}

func TestTokenRevoked(t *testing.T) {
	t.Parallel()
	g, c, r := start(t, 4401, "old")
	if why := next[disconnected](t, r); why != (disconnected{Refused: true, TokenRevoked: true}) {
		t.Fatalf("%+v", why)
	}
	g.Refuse(0)
	c.Reconnect()
	next[approving](t, r) // it did not send the old token again
	next[connected](t, r)
}

// TestNoAnswer tells a Pureplay that is closed from one that turns the app away for now.
func TestNoAnswer(t *testing.T) {
	t.Parallel()
	_, _, away := start(t, 4429, "token")
	if why := next[disconnected](t, away); why != (disconnected{}) {
		t.Errorf("turned away: %+v", why)
	}
	closed := make(recorder, 1000)
	helpers.Background(t, pureplay.NewClient(helpers.FreeAddr(t), "test", "token", closed).Run)
	if why := next[disconnected](t, closed); why != (disconnected{NoAnswer: true}) {
		t.Errorf("closed: %+v", why)
	}
}
