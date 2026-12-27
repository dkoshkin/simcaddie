// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

const startupPath = "/api/startup"

type fakeStartup struct {
	mu        sync.Mutex
	on        bool
	err       error
	wait      chan struct{} // until it is closed, or nil
	asked     chan struct{}
	refreshed int
}

func (s *fakeStartup) slow() {
	if s.wait != nil {
		s.asked <- struct{}{}
		<-s.wait
	}
}

func (s *fakeStartup) On() (bool, error) {
	s.slow()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.on, nil
}

func (s *fakeStartup) Refresh() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshed++
	return s.err
}

func (s *fakeStartup) Set(on bool) error {
	s.slow()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err == nil {
		s.on = on
	}
	return s.err
}

func TestStartupSetting(t *testing.T) {
	a, _ := newTestApp(t)
	is := func(want startupView) {
		t.Helper()
		var got startupView
		if err := json.Unmarshal([]byte(text(t, ask(t, a, http.MethodGet, startupPath, ""))), &got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	}
	set := func(body string, want int) string {
		t.Helper()
		resp := ask(t, a, http.MethodPost, startupPath, body)
		if resp.StatusCode != want {
			t.Errorf("%s: got %s, want %d", body, resp.Status, want)
		}
		return text(t, resp)
	}
	is(startupView{})
	set(`{"on":true}`, http.StatusNotFound)
	a.refreshStartup() // does nothing

	s := &fakeStartup{}
	a.opts.Startup = s
	is(startupView{Supported: true})
	set(`{"on":true}`, http.StatusNoContent)
	is(startupView{Supported: true, On: true})
	s.on = false // changed outside the app
	is(startupView{Supported: true})
	set("{", http.StatusBadRequest)

	s.err = errors.New("access is denied")
	if got := set(`{"on":true}`, http.StatusUnprocessableEntity); got != "Access is denied." {
		t.Errorf("got %q", got)
	}
	is(startupView{Supported: true})
	a.refreshStartup() // only logs it
	if s.refreshed != 1 {
		t.Errorf("refreshed %d times", s.refreshed)
	}
}

// TestRunStartsEverything runs the whole app, but without a folder for the speech engine.
func TestRunStartsEverything(t *testing.T) {
	a, _ := newTestApp(t)
	a.opts.CacheDir = filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(a.opts.CacheDir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	setAddress(t, a, "127.0.0.1:1")
	s := &fakeStartup{}
	a.opts.Startup = s
	a.opts.Speakers = (&fakeSpeakers{}).list
	chooseSpeaker(t, a, headset)
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { a.Run(ctx); close(done) }()
	until(t, "refreshed", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.refreshed == 1
	})
	until(t, "looked for the speaker", func() bool { return a.view().SpeakerProblem == unplugged })
	until(t, "speech failed", func() bool { return a.view().Speech.Text != "" })
	stop()
	<-done
}

func TestSlowStartupSetting(t *testing.T) {
	a, _ := newTestApp(t)
	s := &fakeStartup{wait: make(chan struct{}), asked: make(chan struct{})}
	a.opts.Startup = s
	done := make(chan struct{}, 2)
	go func() { ask(t, a, http.MethodGet, startupPath, ""); done <- struct{}{} }()
	<-s.asked
	go func() { ask(t, a, http.MethodPost, startupPath, `{"on":true}`); done <- struct{}{} }()
	<-s.asked
	free := make(chan struct{})
	go func() { a.view(); close(free) }()
	select {
	case <-free:
	case <-time.After(3 * time.Second):
		t.Error("the app waits for it")
	}
	close(s.wait)
	<-done
	<-done
}
