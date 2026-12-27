// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

const (
	doSpeaker       = "speaker"
	doSounds        = "sounds"
	speakersPath    = "/api/speakers"
	testSpeakerPath = "/api/speakers/test"
)

// fakeSpeakers are the output devices that are plugged in.
type fakeSpeakers struct {
	mu    sync.Mutex
	names []string
}

func (s *fakeSpeakers) list() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.names)
}

func (s *fakeSpeakers) plug(names ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.names = names
}

func chooseSpeaker(t *testing.T, a *App, name string) {
	t.Helper()
	if err := a.act(&action{Do: doSpeaker, Name: name}); err != nil {
		t.Fatal(err)
	}
}

func TestChooseSpeaker(t *testing.T) {
	a, _ := newTestApp(t)
	s := &sounds{}
	a.opts.Tone = s.tone
	is := func(a *App, want string) {
		t.Helper()
		run(t, a, "go to sleep")
		if got := s.take(); !slices.Equal(got, []bool{high}) || s.on != want {
			t.Errorf("a command that works: played %v on %q, want %q", got, s.on, want)
		}
		run(t, a, "wake up")
		s.take()
		a.say(a.cfg.Wake + " dance")
		if got := s.take(); !slices.Equal(got, []bool{low}) || s.on != want {
			t.Errorf("a command that fails: played %v on %q, want %q", got, s.on, want)
		}
		if got := a.view().Speaker; got != want {
			t.Errorf("the page shows %q, want %q", got, want)
		}
	}
	is(a, "")
	chooseSpeaker(t, a, headset)
	is(a, headset)
	again, err := New(&a.opts)
	if err != nil {
		t.Fatal(err)
	}
	is(again, headset)
	chooseSpeaker(t, again, "")
	is(again, "")
}

func TestSpeakers(t *testing.T) {
	a, _ := newTestApp(t)
	is := func(supported bool, names ...string) {
		t.Helper()
		var got speakersView
		if err := json.Unmarshal([]byte(text(t, ask(t, a, http.MethodGet, speakersPath, ""))), &got); err != nil {
			t.Fatal(err)
		}
		if got.Supported != supported || got.Names == nil || !slices.Equal(got.Names, names) {
			t.Errorf("got %+v, want %v and %q", got, supported, names)
		}
	}
	is(false)
	if resp := ask(t, a, http.MethodPost, testSpeakerPath, ""); resp.StatusCode != http.StatusNotFound {
		t.Error(resp.Status)
	}
	s := &fakeSpeakers{}
	a.opts.Speakers = s.list
	is(true)
	s.plug("TV", headset)
	is(true, "TV", headset)
}

func TestTestSound(t *testing.T) {
	a, _ := newTestApp(t)
	s, devices := &sounds{}, &fakeSpeakers{names: []string{headset}}
	a.opts.Speakers = devices.list
	a.opts.Tone = func(speaker string, good bool) {
		if !a.mu.TryLock() {
			t.Error("the app waits for the sound")
		} else {
			a.mu.Unlock()
		}
		s.tone(speaker, good)
	}
	if err := a.act(&action{Do: doSounds}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", headset} {
		chooseSpeaker(t, a, name)
		resp := ask(t, a, http.MethodPost, testSpeakerPath, "")
		if got := s.take(); resp.StatusCode != http.StatusNoContent || !slices.Equal(got, []bool{high}) ||
			s.on != name {
			t.Errorf("%s: played %v on %q, want %q", resp.Status, got, s.on, name)
		}
	}
	devices.plug()
	resp := ask(t, a, http.MethodPost, testSpeakerPath, "")
	if got := text(t, resp); resp.StatusCode != http.StatusUnprocessableEntity || got != unplugged+"." {
		t.Errorf("%s: %q", resp.Status, got)
	}
	if got := s.take(); len(got) != 0 || len(a.view().History) != 0 {
		t.Errorf("played %v, history %+v", got, a.view().History)
	}
}

func TestSpeakerProblem(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := newTestApp(t)
		s := &fakeSpeakers{names: []string{headset}}
		a.opts.Speakers = s.list
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { a.watchSpeaker(ctx); close(done) }()
		is := func(want string) {
			t.Helper()
			if got := a.view().SpeakerProblem; got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		}
		chooseSpeaker(t, a, headset)
		synctest.Wait()
		is("")
		s.plug()
		a.mu.Lock()
		told := a.watchers
		a.mu.Unlock()
		time.Sleep(speakerCheck)
		synctest.Wait()
		is(unplugged)
		select {
		case <-told:
		default:
			t.Error("the page was not told")
		}
		s.plug(headset)
		time.Sleep(speakerCheck)
		synctest.Wait()
		is("")

		chooseSpeaker(t, a, "TV")
		synctest.Wait() // no time passes
		is("TV is unplugged")
		chooseSpeaker(t, a, "")
		is("")
		time.Sleep(speakerCheck)
		synctest.Wait()
		is("")
		stop()
		<-done
	})
}

func TestSlowSpeakerList(t *testing.T) {
	a, _ := newTestApp(t)
	chooseSpeaker(t, a, headset)
	wait, asked := make(chan struct{}), make(chan struct{})
	a.opts.Speakers = func() []string { asked <- struct{}{}; <-wait; return nil }
	ctx, stop := context.WithCancel(t.Context())
	var running sync.WaitGroup
	running.Go(func() { ask(t, a, http.MethodGet, speakersPath, "") })
	<-asked
	running.Go(func() { ask(t, a, http.MethodPost, testSpeakerPath, "") })
	<-asked
	running.Go(func() { a.watchSpeaker(ctx) })
	<-asked
	free := make(chan struct{})
	go func() { a.say("jupiter go to sleep"); close(free) }()
	select {
	case <-free:
	case <-time.After(3 * time.Second):
		t.Error("the app waits for it")
	}
	stop()
	close(wait)
	running.Wait()
}
