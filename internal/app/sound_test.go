// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

const high, low = true, false

// sounds keeps what an app played.
type sounds struct {
	mu     sync.Mutex
	played []bool
	on     string // the device of the last one
}

func (s *sounds) tone(speaker string, good bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.played = append(s.played, good)
	s.on = speaker
}

// take is what was played since the last time.
func (s *sounds) take() []bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	played := s.played
	s.played = nil
	return played
}

func TestSounds(t *testing.T) {
	a, g := play(t)
	s := &sounds{}
	a.opts.Tone = s.tone
	g.NewShot(1, "d")
	ready(t, a)
	is := func(what string, want ...bool) {
		t.Helper()
		if got := s.take(); !slices.Equal(got, want) {
			t.Errorf("%s: played %v, want %v", what, got, want)
		}
	}

	a.say(saySevenIron)
	until(t, "7 iron", func() bool { return g.Current() == "7" && a.last().State == stateDone })
	is("a club", high)
	a.say("jupiter five hybrid")
	is("a club that is not in the bag", low)
	a.say("jupiter dance")
	is("not a command", low)
	a.say("seven iron")
	a.say(wake)
	is("without the wake word, or only the wake word")

	a.opts.Press = func(string) error { return errors.New("no window") }
	a.say(sayMulligan)
	until(t, "the key", func() bool { return a.last().State == stateFailed })
	is("a key that cannot be pressed", low)
	a.opts.Press = func(string) error { return nil }
	a.say(sayMulligan)
	until(t, "the key", func() bool { return a.last().State == stateDone })
	is("a key", high)

	a.say("jupiter go to sleep")
	is("go to sleep", high)
	a.say("jupiter eight iron")
	is("paused")
	a.say("jupiter wake up")
	is("wake up", high)

	g.Mute()
	a.say("jupiter aim left")
	is("before Pureplay answers", high)
	refuse := func() {
		a.update(func() {
			for id := range a.pending {
				a.reply(id, &pureplay.Reply{})
			}
			a.apply()
		})
	}
	refuse()
	is("Pureplay refused", low)
	a.say("jupiter eight iron")
	is("before Pureplay answers", high)
	for range maxTries {
		is("not given up yet")
		refuse()
	}
	is("Pureplay refused the club", low)

	a.say("jupiter aim left")
	is("before Pureplay answers", high)
	g.Disconnect()
	until(t, "no answer", func() bool { return a.last().State == stateFailed })
	is("Pureplay did not answer", low)
	for _, say := range []string{"jupiter aim left", saySevenIron} {
		a.say(say)
		is("not connected: "+say, low)
	}
}

func TestSoundsSetting(t *testing.T) {
	a, _ := newTestApp(t)
	s := &sounds{}
	a.opts.Tone = s.tone
	check := func(a *App, on bool) {
		t.Helper()
		if got := a.view().Sounds; got != on {
			t.Errorf("the page shows %v, want %v", got, on)
		}
		run(t, a, "go to sleep")
		if got := len(s.take()); (got > 0) != on {
			t.Errorf("sounds are %v, but played %d", on, got)
		}
	}
	turn := func(a *App, on bool) {
		t.Helper()
		if err := a.act(&action{Do: doSounds, On: on}); err != nil {
			t.Fatal(err)
		}
	}
	check(a, true) // the default
	turn(a, false)
	check(a, false)
	again, err := New(&a.opts)
	if err != nil {
		t.Fatal(err)
	}
	check(again, false)
	turn(again, true)
	check(again, true)
}

// run clicks a command on the page.
func run(t *testing.T, a *App, name string) {
	t.Helper()
	if err := a.act(&action{Do: doRun, Name: name}); err != nil {
		t.Fatal(err)
	}
}
