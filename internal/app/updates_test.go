// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dkoshkin/simcaddie/internal/update"
)

const doUpdates = "updates"

type fakeUpdates struct {
	mu    sync.Mutex
	found *update.Release
	err   error
	asked int
	slow  time.Duration
}

func (u *fakeUpdates) Latest(ctx context.Context) (*update.Release, error) {
	u.mu.Lock()
	u.asked++
	found, err, slow := u.found, u.err, u.slow
	u.mu.Unlock()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(slow):
		return found, err
	}
}

func (u *fakeUpdates) set(found *update.Release, err error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.found, u.err = found, err
}

func newRelease() *update.Release {
	return &update.Release{Version: "0.2.0", URL: "https://github.com/dkoshkin/simcaddie/releases/tag/v0.2.0"}
}

// testUpdates runs the checks of an app on a fake clock. asked fails the test unless there have
// been that many checks.
func testUpdates(t *testing.T, u *fakeUpdates, test func(t *testing.T, a *App, asked func(int))) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		a, _ := newTestApp(t)
		a.opts.Version, a.opts.Updates = "0.1.0", u
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { a.runUpdates(ctx); close(done) }()
		defer func() { stop(); <-done }()
		test(t, a, func(want int) {
			t.Helper()
			synctest.Wait()
			u.mu.Lock()
			defer u.mu.Unlock()
			if u.asked != want {
				t.Fatalf("checked %d times, want %d", u.asked, want)
			}
		})
	})
}

func setCheck(t *testing.T, a *App, on bool) {
	t.Helper()
	if err := a.act(&action{Do: doUpdates, On: on}); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateNotice(t *testing.T) {
	u := &fakeUpdates{found: newRelease()}
	testUpdates(t, u, func(t *testing.T, a *App, asked func(int)) {
		t.Helper()
		asked(1)
		s := a.view()
		if s.Install.Supported {
			t.Error("offers to install it without an installer, as on a Mac")
		}
		if err := a.act(&action{Do: doInstall}); err == nil {
			t.Error("accepted a request to install it")
		}
		if s.Version != "0.1.0" || !s.CheckUpdates || s.Newer == nil || *s.Newer != *newRelease() {
			t.Errorf("version %q, checks %v, newer %+v", s.Version, s.CheckUpdates, s.Newer)
		}
		if got := a.NewVersion(); got != "0.2.0" {
			t.Errorf("the menu has %q", got)
		}
		u.set(nil, nil) // the release was taken back
		time.Sleep(checkEvery)
		asked(2)
		if a.view().Newer != nil || a.NewVersion() != "" {
			t.Error("still offered")
		}
	})
}

func TestCheckAgain(t *testing.T) {
	u := &fakeUpdates{err: errors.New("no such host")}
	testUpdates(t, u, func(t *testing.T, a *App, asked func(int)) {
		t.Helper()
		asked(1)
		if s := a.view(); s.Problem != "" || s.Newer != nil {
			t.Errorf("the page shows %q, %+v", s.Problem, s.Newer)
		}
		time.Sleep(checkRetry - time.Second)
		asked(1)
		u.set(newRelease(), nil)
		time.Sleep(time.Second)
		asked(2)
		time.Sleep(checkEvery - time.Second)
		asked(2)
		u.set(nil, errors.New("no such host"))
		time.Sleep(time.Second)
		asked(3)
		if a.view().Newer == nil {
			t.Error("forgot what it had found")
		}
	})
}

func TestSlowCheck(t *testing.T) {
	u := &fakeUpdates{found: newRelease(), slow: time.Minute}
	testUpdates(t, u, func(t *testing.T, a *App, asked func(int)) {
		t.Helper()
		asked(1)
		a.say("jupiter go to sleep")
		if s := a.view(); !s.Paused || s.Newer != nil {
			t.Errorf("paused %v, newer %+v", s.Paused, s.Newer)
		}
		setCheck(t, a, false)
		time.Sleep(time.Minute) // the answer comes after it was turned off
		asked(1)
		if a.view().Newer != nil {
			t.Error("shows a notice while turned off")
		}
	})
}

func TestCheckUpdatesSetting(t *testing.T) {
	u := &fakeUpdates{found: newRelease()}
	testUpdates(t, u, func(t *testing.T, a *App, asked func(int)) {
		t.Helper()
		asked(1)
		setCheck(t, a, true) // it already was
		asked(1)
		setCheck(t, a, false)
		if s := a.view(); s.Newer != nil || s.CheckUpdates || a.NewVersion() != "" {
			t.Errorf("checks %v, newer %+v", s.CheckUpdates, s.Newer)
		}
		time.Sleep(3 * checkEvery)
		asked(1)

		again, err := New(&a.opts)
		if err != nil {
			t.Fatal(err)
		}
		ctx, stop := context.WithTimeout(t.Context(), checkEvery)
		defer stop()
		again.runUpdates(ctx)
		asked(1)

		setCheck(t, a, true)
		asked(2)
		if a.view().Newer == nil {
			t.Error("not shown again")
		}
	})
}

// TestWithoutUpdates has an app that cannot look for them.
func TestWithoutUpdates(t *testing.T) {
	a, _ := newTestApp(t)
	a.runUpdates(t.Context()) // returns at once
	if a.NewVersion() != "" {
		t.Error("offers a version")
	}
}
