// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"bytes"
	"errors"
	"log"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

const (
	toneLength = 160 * time.Millisecond

	desk, headset = "Desk", "Headset"

	playedLow, playedHigh, closed = "low", "high", "shut" // what a fakeSpeaker did
)

// fakeSpeaker writes down what happens to it.
type fakeSpeaker struct {
	mu     sync.Mutex
	did    []string
	slow   time.Duration
	broken error
	names  []string // plugged in
}

func (s *fakeSpeaker) add(what string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.did = append(s.did, what)
}

func (s *fakeSpeaker) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.did)
}

func (s *fakeSpeaker) setBroken(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.broken = err
}

func (s *fakeSpeaker) isBroken() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.broken
}

func (s *fakeSpeaker) plug(names ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.names = names
}

func (s *fakeSpeaker) speakers() (found []device) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, name := range s.names {
		found = append(found, device{id: uint32(i), name: name})
	}
	return found
}

func (s *fakeSpeaker) play(to *device, wav []byte) (playing func() bool, shut func(), err error) {
	time.Sleep(s.slow)
	if err := s.isBroken(); err != nil {
		s.add("broken")
		return nil, nil, err
	}
	name := playedLow
	if bytes.Equal(wav, tones()[1]) {
		name = playedHigh
	}
	if to != nil {
		name += " on " + to.name
	}
	s.add(name)
	end := time.Now().Add(toneLength)
	return func() bool { return time.Now().Before(end) }, func() { s.add(closed) }, nil
}

// withPlayer runs a test in simulated time, and then checks what the speaker did.
func withPlayer(t *testing.T, s *fakeSpeaker, want []string, test func(p player)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		p := make(player, 1)
		done := make(chan struct{})
		go func() { p.run(s); close(done) }()
		test(p)
		time.Sleep(10 * time.Second)
		close(p)
		<-done
		if !slices.Equal(s.did, want) {
			t.Errorf("the speaker did %q, want %q", s.did, want)
		}
	})
}

func TestSpeakerCloses(t *testing.T) {
	s := &fakeSpeaker{}
	withPlayer(t, s, []string{playedLow, closed, playedHigh, closed}, func(p player) {
		p.play(sound{wav: tones()[0]})
		time.Sleep(toneLength / 2)
		synctest.Wait()
		if s.count() != 1 {
			t.Error("the sound was cut off")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if s.count() != 2 {
			t.Error("still open a second later")
		}
		p.play(sound{wav: tones()[1]})
	})
}

func TestNewToneReplaces(t *testing.T) {
	s := &fakeSpeaker{}
	withPlayer(t, s, []string{playedHigh, closed, playedLow, closed}, func(p player) {
		p.play(sound{wav: tones()[1]})
		time.Sleep(toneLength / 2)
		p.play(sound{wav: tones()[0]})
		synctest.Wait() // no time passes
		if s.count() != 3 {
			t.Error("the first sound was not cut off for the new one")
		}
	})
}

func TestSlowSpeaker(t *testing.T) {
	low, high := tones()[0], tones()[1]
	// Only the newest is still wanted once the first is open.
	withPlayer(t, &fakeSpeaker{slow: 3 * time.Second}, []string{playedLow, closed, playedHigh, closed}, func(p player) {
		start := time.Now()
		p.play(sound{wav: low})
		synctest.Wait()
		for _, wav := range [][]byte{low, low, high} {
			p.play(sound{wav: wav})
		}
		if waited := time.Since(start); waited != 0 {
			t.Errorf("the app waited %v", waited)
		}
	})
}

func TestBrokenSpeaker(t *testing.T) {
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	s := &fakeSpeaker{broken: errors.New("no speaker")}
	withPlayer(t, s, []string{"broken", playedHigh, closed}, func(p player) {
		p.play(sound{wav: tones()[0]})
		synctest.Wait()
		s.setBroken(nil)
		p.play(sound{wav: tones()[1]})
	})
	if !strings.Contains(out.String(), "sound: no speaker") {
		t.Errorf("logged %q", out.String())
	}
}

func TestFindSpeaker(t *testing.T) {
	s := &fakeSpeaker{names: []string{desk, headset, headset}}
	if got, err := findSpeaker(s, ""); got != nil || err != nil {
		t.Errorf("default: got %+v, %v", got, err)
	}
	if got, err := findSpeaker(s, headset); err != nil || got.id != 1 {
		t.Errorf("got %+v, %v, want the first of that name", got, err)
	}
	if _, err := findSpeaker(s, "TV"); err == nil || err.Error() != "TV is unplugged" {
		t.Errorf("got %v", err)
	}
}

func TestUnpluggedSpeaker(t *testing.T) {
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	s := &fakeSpeaker{names: []string{desk, headset}}
	want := []string{"low on Headset", closed, "high on Headset", closed, playedHigh, closed}
	withPlayer(t, s, want, func(p player) {
		on := func(name string, wav []byte) {
			p.play(sound{name, wav})
			time.Sleep(time.Second)
		}
		on(headset, tones()[0])
		s.plug(desk)
		on(headset, tones()[0])
		s.plug(desk, headset)
		on(headset, tones()[1])
		on("", tones()[1])
	})
	if !strings.Contains(out.String(), "sound: Headset is unplugged") {
		t.Errorf("logged %q", out.String())
	}
}

// TestSystemSpeaker plays silence on the real devices. CI has none, so there it only shows that asking
// for them and failing to open one do no harm.
func TestSystemSpeaker(t *testing.T) {
	s, err := systemSpeaker()
	if err != nil {
		t.Fatal(err)
	}
	silence := EncodeWAV(make([]int16, toneRate/10), toneRate) // 100 ms
	names := Speakers()
	if slices.Contains(names, "") {
		t.Errorf("a device without a name: %q", names)
	}
	for _, name := range append([]string{""}, names...) {
		start := time.Now()
		if _, err := make(player, 1).playOn(s, sound{name, silence}); err != nil {
			t.Logf("%q: %v", name, err)
		} else if took := time.Since(start); took >= toneTimeout {
			t.Errorf("%q never said that the sound ended", name)
		}
	}
	if err := playSound(sound{wav: silence}); err != nil {
		t.Error(err)
	}
}
