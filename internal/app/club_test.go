// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dkoshkin/simcaddie/internal/phrases"
	"github.com/dkoshkin/simcaddie/internal/pureplay"
	"github.com/dkoshkin/simcaddie/test/fakes"
)

const (
	moreClub, lessClub       = "more club", "less club"
	sayMoreClub, sayLessClub = wake + " " + moreClub, wake + " " + lessClub
)

// playFrom is a round with a shot that is ready, on a club.
func playFrom(t *testing.T, club string) (*App, *fakes.Game) {
	t.Helper()
	a, g := play(t)
	g.NewShot(1, club)
	ready(t, a)
	return a, g
}

// isOn waits until the last command is done and Pureplay is on a club.
func isOn(t *testing.T, a *App, g *fakes.Game, club string) {
	t.Helper()
	until(t, "on "+club, func() bool { return g.Current() == club && a.last().State == stateDone })
}

// refused checks that the last command failed, and that Pureplay was sent nothing.
func refused(t *testing.T, a *App, g *fakes.Game, why string) {
	t.Helper()
	if e := a.last(); e.State != stateFailed || e.Result != why {
		t.Errorf("got %+v, want %q", e, why)
	}
	if sent := g.Commands(); len(sent) != 0 {
		t.Errorf("sent %q", sent)
	}
}

func TestClubStep(t *testing.T) {
	for _, x := range []struct{ from, say, to, name string }{
		{"7", sayMoreClub, "6", "6 Iron"},
		{"7", sayLessClub, "8", "8 Iron"},
		{"gw", sayLessClub, "52", "52°"}, // both are gap wedges to Pureplay
		{"52", sayMoreClub, "gw", "GW"},
	} {
		a, g := playFrom(t, x.from)
		a.say(x.say)
		isOn(t, a, g, x.to)
		if e := a.last(); e.Label != x.name || e.Result != "Pureplay is on your "+x.name+"." {
			t.Errorf("%s from %s: %+v", x.say, x.from, e)
		}
	}
}

func TestClubStepEnds(t *testing.T) {
	const putter = "More club and less club do not work from the putter."
	for _, x := range []struct{ club, say, why string }{
		{"d", sayMoreClub, "You are on your longest club."},
		{"56", sayLessClub, "You are on your shortest club."},
		{"p", sayMoreClub, putter},
		{"p", sayLessClub, putter},
	} {
		a, g := playFrom(t, x.club)
		a.say(x.say)
		refused(t, a, g, x.why)
	}
}

func TestClubStepUnknownClub(t *testing.T) {
	gone := "gone"
	for _, id := range []*string{nil, &gone} {
		a, g := playFrom(t, "7")
		a.update(func() { a.active().ClubID = id })
		a.say(sayMoreClub)
		refused(t, a, g, "Pureplay did not say which club you are on.")
	}
}

func TestClubStepNotReady(t *testing.T) {
	for what, start := range map[string]func(a *App, g *fakes.Game){
		"ball moving": func(a *App, _ *fakes.Game) {
			until(t, "the ball in the air", func() bool { return !isReady(a) })
		},
		"other player": func(a *App, g *fakes.Game) {
			g.NewShot(2, "d")
			until(t, "their turn", func() bool { return a.view().Player == "" })
		},
	} {
		t.Run(what, func(t *testing.T) {
			a, g := playFrom(t, "7")
			g.Hit()
			start(a, g)
			a.say(sayMoreClub)
			refused(t, a, g, notNow)
			g.NewShot(1, "8")
			ready(t, a)
			time.Sleep(50 * time.Millisecond)
			refused(t, a, g, notNow)
		})
	}
}

func isReady(a *App) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.isAllowed(pureplay.SetClub)
}

func TestClubStepKeepsWaitingClub(t *testing.T) {
	a, g := playFrom(t, "d")
	g.Hit()
	until(t, "the ball in the air", func() bool { return !isReady(a) })
	a.say(saySevenIron)
	a.say(sayMoreClub)
	refused(t, a, g, notNow)
	g.NewShot(1, "9")
	until(t, "7 iron", func() bool { return g.Current() == "7" && a.view().History[1].State == stateDone })
}

func TestClubStepOnlyOnce(t *testing.T) {
	a, g := playFrom(t, "7")
	a.say(sayMoreClub)
	isOn(t, a, g, "6")
	a.update(func() { a.setReadiness(&pureplay.Readiness{Controllable: true, AllowedCommands: a.game.allowed}) })
	if sent := g.Commands(); !slices.Equal(sent, []string{"6"}) {
		t.Fatalf("sent %q", sent)
	}
	seven := "7"
	a.update(func() { a.onEvent(&pureplay.ClubChanged{PlayerID: 1, ClubID: &seven, Reason: "auto"}) })
	until(t, "asked again", func() bool { return len(g.Commands()) == 2 })
	if sent := g.Commands(); sent[1] != "6" {
		t.Errorf("sent %q", sent)
	}
}

func TestClubStepYields(t *testing.T) {
	a, g := playFrom(t, "7")
	a.say(sayMoreClub)
	isOn(t, a, g, "6")
	g.Choose("9")
	until(t, "9 iron", func() bool { return a.view().Club == nineIron })
	time.Sleep(50 * time.Millisecond)
	if g.Current() != "9" {
		t.Error("fought the player's own choice")
	}

	a.say(sayMoreClub)
	isOn(t, a, g, "8")
	g.Hit()
	g.NewShot(1, "pw")
	until(t, "the next shot", func() bool { return a.view().Club == "PW" })
	time.Sleep(50 * time.Millisecond)
	if g.Current() != "pw" {
		t.Errorf("carried over to the next shot: %s", g.Current())
	}
}

// TestClubStepTwice also has a club by name first, because both start from what was asked for.
func TestClubStepTwice(t *testing.T) {
	for first, want := range map[string]string{sayMoreClub: "6", saySevenIron: "6"} {
		a, g := playFrom(t, "8")
		a.update(func() { // so that Pureplay cannot answer in between
			now := time.Now()
			for _, say := range []string{first, sayMoreClub} {
				cmd, _ := a.book.Command(strings.TrimPrefix(say, wake+" "))
				a.run(cmd, say, now)
			}
		})
		isOn(t, a, g, want)
		if e := a.view().History[1]; e.State != stateFailed || e.Result != replaced {
			t.Errorf("%s: %+v", first, e)
		}
	}
}

func TestClubStepDisconnected(t *testing.T) {
	a, g := playFrom(t, "7")
	g.Mute()
	a.say(sayMoreClub)
	if e := a.last(); e.State != stateWaiting {
		t.Fatalf("%+v", e)
	}
	g.Disconnect()
	until(t, "told about it", func() bool {
		e := a.last()
		return e.State == stateFailed && strings.Contains(e.Result, "disconnected")
	})
	a.say(saySevenIron)
	named := a.last()
	a.say(sayMoreClub)
	if e := a.last(); e.State != stateFailed || e.Result != named.Result {
		t.Errorf("got %+v, want %q", e, named.Result)
	}
}

func TestOwnMoreClubWins(t *testing.T) {
	a, pressed := newTestApp(t)
	a.cfg.Keys = append(a.cfg.Keys, phrases.KeyCommand{Phrases: []string{moreClub}, Key: "u"})
	a.rebuild()
	a.say(sayMoreClub)
	if key := <-pressed; key != "u" {
		t.Errorf("pressed %q", key)
	}
}
