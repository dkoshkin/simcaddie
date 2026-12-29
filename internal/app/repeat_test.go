// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"slices"
	"testing"
	"time"

	"github.com/dkoshkin/simcaddie/internal/phrases"
	"github.com/dkoshkin/simcaddie/test/fakes"
	"github.com/dkoshkin/simcaddie/test/helpers"
)

const aimLeft, aimLeftSent = "aim left", "aim.nudge -1.91"

// hearAt is a sentence that ended at some time.
func (a *App) hearAt(words []phrases.Word, ended time.Time) {
	a.update(func() { a.heard(words, ended) })
}

// repeating is a round on a club, with "aim left" just said after the wake word.
func repeating(t *testing.T, club string) (*App, *fakes.Game) {
	t.Helper()
	a, g := playFrom(t, club)
	a.say(sayAimLeft)
	done(t, a, g, 1)
	return a, g
}

// done waits until Pureplay got this many commands and the last one is done.
func done(t *testing.T, a *App, g *fakes.Game, sent int) {
	t.Helper()
	until(t, "the command is done", func() bool { return len(g.Commands()) == sent && a.last().State == stateDone })
}

// ignored checks that a sentence does nothing at all.
func ignored(t *testing.T, a *App, g *fakes.Game, words []phrases.Word, ended time.Time) {
	t.Helper()
	logged := helpers.CaptureLog(t)
	history, sent := a.view().History, g.Commands()
	a.hearAt(words, ended)
	if now := a.view().History; !slices.Equal(now, history) {
		t.Errorf("%v: history is %+v", words, now)
	}
	if logged.Len() > 0 {
		t.Errorf("%v: logged %q", words, logged)
	}
	time.Sleep(20 * time.Millisecond)
	if now := g.Commands(); !slices.Equal(now, sent) {
		t.Errorf("%v: sent %q", words, now)
	}
}

func TestRepeat(t *testing.T) {
	a, g := repeating(t, "7")
	for i, x := range []struct{ say, sent string }{
		{"aim a little left", "aim.nudge -0.76"},
		{moreClub, "6"},
		{lessClub, "7"},
		{"reset aim", "aim.reset 0.00"},
		{"aim right ten feet", "aim.nudge 1.27"},
	} {
		a.say(x.say)
		done(t, a, g, i+2)
		if got := lastSent(g); got != x.sent {
			t.Errorf("%s: sent %q, want %q", x.say, got, x.sent)
		}
	}

	a, g = playFrom(t, "7")
	a.say(sayMoreClub)
	isOn(t, a, g, "6")
	a.say(moreClub)
	isOn(t, a, g, "5h")
}

func TestRepeatTime(t *testing.T) {
	a, g := playFrom(t, "7")
	start := time.Now()
	a.hearAt(helpers.Words(sayAimLeft), start)
	done(t, a, g, 1)
	words := helpers.Words(aimLeft)
	long := time.Duration(words[len(words)-1].End * float64(time.Second))

	next := start.Add(repeatFor + long - 100*time.Millisecond) // it started just in time
	a.tick(next)
	a.hearAt(words, next)
	done(t, a, g, 2)

	next = next.Add(repeatFor + long - 100*time.Millisecond) // counted from the one before
	a.hearAt(words, next)
	done(t, a, g, 3)

	ignored(t, a, g, words, next.Add(repeatFor+long+100*time.Millisecond))
}

func TestRepeatIgnoresTheRest(t *testing.T) {
	a, g := repeating(t, "7")
	a.opts.Press = func(key string) error { t.Errorf("pressed %s", key); return nil }
	a.opts.Tone = func(string, bool) { t.Error("made a sound") }
	for _, say := range []string{
		mulligan, "seven iron", "suggested club", "go to sleep", "left", "more", "you need more club", "nice driver",
	} {
		ignored(t, a, g, helpers.Words(say), time.Now())
	}
	a.opts.Tone = func(string, bool) {}
	a.say(aimLeft)
	done(t, a, g, 2)
}

func TestRepeatIgnoresTalk(t *testing.T) {
	noise := func(seconds float64) phrases.Word {
		return phrases.Word{Text: "[unk]", Conf: 1, Start: 1 - seconds, End: 1}
	}
	said := []phrases.Word{
		{Text: "more", Conf: 1, Start: 1, End: 1.3},
		{Text: "club", Conf: 1, Start: 1.3, End: 1.6},
	}
	hey := phrases.Word{Text: wake, Conf: 1, End: 0.3}

	a, g := repeating(t, "7")
	ignored(t, a, g, slices.Concat([]phrases.Word{noise(0.4)}, said), time.Now())
	ignored(t, a, g, slices.Concat(said, []phrases.Word{{Text: "[unk]", Conf: 1, Start: 1.6, End: 2}}), time.Now())
	a.hearAt(slices.Concat([]phrases.Word{noise(0.2)}, said), time.Now()) // a breath
	isOn(t, a, g, "6")
	a.hearAt(slices.Concat([]phrases.Word{hey, noise(0.4)}, said), time.Now())
	isOn(t, a, g, "5h")
}

func TestRepeatUnclear(t *testing.T) {
	a, g := repeating(t, "7")
	unsure := helpers.Words(aimLeft)
	unsure[1].Conf = 0.5
	a.hearAt(unsure, time.Now())
	if e := a.last(); e.State != stateFailed || e.Result != "That was not clear. Say it again." {
		t.Errorf("%+v", e)
	}
	a.say(aimLeft)
	done(t, a, g, 2)
	if sent := g.Commands(); !slices.Equal(sent, []string{aimLeftSent, aimLeftSent}) {
		t.Errorf("sent %q", sent)
	}

	// It gives no extra time either.
	start := time.Now()
	a.hearAt(helpers.Words(sayAimLeft), start)
	done(t, a, g, 3)
	a.hearAt(unsure, start.Add(repeatFor-time.Second))
	ignored(t, a, g, helpers.Words(aimLeft), start.Add(2*repeatFor-2*time.Second))
}

func TestRepeatCloses(t *testing.T) {
	for what, end := range map[string]func(a *App, g *fakes.Game){
		"shot hit": func(a *App, g *fakes.Game) {
			g.Hit()
			until(t, "the ball in the air", func() bool { return !isReady(a) })
		},
		"next shot": func(a *App, g *fakes.Game) {
			g.NewShot(1, "9")
			until(t, "the next shot", func() bool { return a.view().Club == nineIron && isReady(a) })
		},
		"other player": func(a *App, g *fakes.Game) {
			g.NewShot(2, "d")
			until(t, "their turn", func() bool { return a.view().Player == "" })
		},
		"disconnected": func(a *App, g *fakes.Game) {
			g.Disconnect()
			until(t, "it is lost", func() bool { return a.view().Pureplay.Link != linkConnected })
		},
		"paused by voice": func(a *App, _ *fakes.Game) { a.say(wake + " go to sleep") },
		"paused": func(a *App, _ *fakes.Game) {
			a.SetPaused(true)
			a.SetPaused(false)
		},
		"other command": func(a *App, g *fakes.Game) {
			a.say(saySevenIron)
			isOn(t, a, g, "7")
		},
		"talk": func(a *App, _ *fakes.Game) { a.say(wake + " did you see that") },
	} {
		t.Run(what, func(t *testing.T) {
			a, g := repeating(t, "8")
			end(a, g)
			if a.view().Repeat {
				t.Error("the page says that it goes on")
			}
			ignored(t, a, g, helpers.Words(aimLeft), time.Now())
		})
	}
}

// TestRepeatWakeWord is about the pause after the wake word, in which any command can follow.
func TestRepeatWakeWord(t *testing.T) {
	a, g := repeating(t, "8")
	a.say(wake)
	if s := a.view(); s.Repeat || !s.FollowUp {
		t.Errorf("repeat %v, follow up %v", s.Repeat, s.FollowUp)
	}
	a.say("seven iron")
	isOn(t, a, g, "7")
}

func TestRepeatNotAfterFailure(t *testing.T) {
	a, g := playFrom(t, "d")
	a.say(sayMoreClub)
	refused(t, a, g, "You are on your longest club.")
	ignored(t, a, g, helpers.Words(lessClub), time.Now())

	// It also closes one that was open.
	a.say(sayAimLeft)
	done(t, a, g, 1)
	a.say(moreClub)
	ignored(t, a, g, helpers.Words(lessClub), time.Now())

	g.Hit()
	until(t, "the ball in the air", func() bool { return !isReady(a) })
	a.say(sayAimLeft)
	if e := a.last(); e.Result != notNow {
		t.Errorf("%+v", e)
	}
	ignored(t, a, g, helpers.Words(aimLeft), time.Now())
}

func TestRepeatOnlyAfterRepeatCommands(t *testing.T) {
	for what, do := range map[string]func(a *App){
		"club":   func(a *App) { a.say(saySevenIron) },
		mulligan: func(a *App) { a.say(sayMulligan) },
		"click": func(a *App) {
			if err := a.act(&action{Do: doRun, Name: aimLeft}); err != nil {
				t.Error(err)
			}
		},
	} {
		t.Run(what, func(t *testing.T) {
			a, g := playFrom(t, "8")
			do(a)
			until(t, "it is over", func() bool { return a.last().State != stateWaiting })
			ignored(t, a, g, helpers.Words(aimLeft), time.Now())
		})
	}
}

func TestRepeatOwnCommand(t *testing.T) {
	a, g := playFrom(t, "8")
	a.update(func() {
		a.opts.Press = func(key string) error { t.Errorf("pressed %s", key); return nil }
		a.cfg.Keys = append(a.cfg.Keys, phrases.KeyCommand{Phrases: []string{moreClub}, Key: "u"})
		a.rebuild()
	})
	a.say(sayAimLeft)
	done(t, a, g, 1)
	ignored(t, a, g, helpers.Words(moreClub), time.Now())
}

func TestRepeatStatus(t *testing.T) {
	a, _ := playFrom(t, "8")
	if a.view().Repeat {
		t.Error("open before anything was said")
	}
	a.say(sayAimLeft)
	if !a.view().Repeat {
		t.Error("not open")
	}
	watch := a.watchers
	a.tick(time.Now().Add(repeatFor + time.Second))
	if a.view().Repeat {
		t.Error("still open")
	}
	select {
	case <-watch:
	default:
		t.Error("the page was not told")
	}
}
