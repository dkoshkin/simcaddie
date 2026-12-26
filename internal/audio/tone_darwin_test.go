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

	playedLow, playedHigh, closed = "low", "high", "shut" // what a fakeSpeaker did
)

// fakeSpeaker writes down what happens to it.
type fakeSpeaker struct {
	mu     sync.Mutex
	did    []string
	slow   time.Duration
	broken error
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

func (s *fakeSpeaker) play(wav []byte) (playing func() bool, shut func(), err error) {
	time.Sleep(s.slow)
	if err := s.isBroken(); err != nil {
		s.add("broken")
		return nil, nil, err
	}
	name := playedLow
	if bytes.Equal(wav, tones()[1]) {
		name = playedHigh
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
		p.play(tones()[0])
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
		p.play(tones()[1])
	})
}

func TestNewToneReplaces(t *testing.T) {
	s := &fakeSpeaker{}
	withPlayer(t, s, []string{playedHigh, closed, playedLow, closed}, func(p player) {
		p.play(tones()[1])
		time.Sleep(toneLength / 2)
		p.play(tones()[0])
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
		p.play(low)
		synctest.Wait()
		for _, wav := range [][]byte{low, low, high} {
			p.play(wav)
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
		p.play(tones()[0])
		synctest.Wait()
		s.setBroken(nil)
		p.play(tones()[1])
	})
	if !strings.Contains(out.String(), "sound: no speaker") {
		t.Errorf("logged %q", out.String())
	}
}

// TestMacSpeaker plays silence on the real speaker.
func TestMacSpeaker(t *testing.T) {
	mac, err := apple()
	if err != nil {
		t.Fatal(err)
	}
	if mac.number(systemObject, propDefaultOutput) == 0 {
		t.Skip("this Mac has no speaker")
	}
	start := time.Now()
	playing, shut, err := mac.play(EncodeWAV(make([]int16, toneRate/5), toneRate)) // 200 ms
	if err != nil {
		t.Fatal(err)
	}
	defer shut()
	for playing() {
		if time.Since(start) > toneTimeout {
			t.Fatal("it never ended")
		}
		time.Sleep(toneCheck)
	}
	if took := time.Since(start); took < 150*time.Millisecond {
		t.Errorf("ended after %v, before all of it was played", took)
	}
}
