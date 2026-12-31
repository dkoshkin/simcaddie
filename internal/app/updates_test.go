// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dkoshkin/simcaddie/test/fakes"
	"github.com/dkoshkin/simcaddie/test/helpers"
)

const doUpdates = "updates"

// testUpdates runs the checks of an app on a fake clock. asked fails the test unless there have
// been that many checks.
func testUpdates(t *testing.T, u *fakes.Updates, test func(t *testing.T, a *App, asked func(int))) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		a, _ := newTestApp(t)
		a.opts.Version, a.opts.Updates = oldVersion, u
		helpers.Background(t, a.runUpdates)
		test(t, a, func(want int) {
			t.Helper()
			synctest.Wait()
			if got := u.Asked(); got != want {
				t.Fatalf("checked %d times, want %d", got, want)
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
	u := fakes.NewUpdates(fakes.NewRelease(), nil)
	testUpdates(t, u, func(t *testing.T, a *App, asked func(int)) {
		t.Helper()
		asked(1)
		s := a.view()
		if s.Install.Supported || a.Update().CanInstall {
			t.Error("offers to install it without an installer, as on a Mac")
		}
		if err := a.act(&action{Do: doInstall}); err == nil {
			t.Error("accepted a request to install it")
		}
		if s.Version != oldVersion || !s.CheckUpdates || s.Newer == nil ||
			!reflect.DeepEqual(s.Newer, fakes.NewRelease()) {
			t.Errorf("version %q, checks %v, newer %+v", s.Version, s.CheckUpdates, s.Newer)
		}
		page, _ := json.Marshal(s.Newer)
		if want := `"breaking":[],"features":["Aim"],"fixes":["Sounds"]`; !strings.Contains(string(page), want) {
			t.Errorf("the page gets %s", page)
		}
		if got := a.Update().Version; got != newVersion {
			t.Errorf("the menu has %q", got)
		}
		u.Set(nil, nil) // the release was taken back
		time.Sleep(checkEvery)
		asked(2)
		if a.view().Newer != nil || a.Update().Version != "" {
			t.Error("still offered")
		}
	})
}

func TestCheckAgain(t *testing.T) {
	u := fakes.NewUpdates(nil, errors.New("no such host"))
	testUpdates(t, u, func(t *testing.T, a *App, asked func(int)) {
		t.Helper()
		asked(1)
		if s := a.view(); s.Problem != "" || s.Newer != nil {
			t.Errorf("the page shows %q, %+v", s.Problem, s.Newer)
		}
		time.Sleep(checkEvery - time.Second)
		asked(1)
		u.Set(fakes.NewRelease(), nil)
		time.Sleep(time.Second)
		asked(2)
		time.Sleep(checkEvery - time.Second)
		asked(2)
		u.Set(nil, errors.New("no such host"))
		time.Sleep(time.Second)
		asked(3)
		if a.view().Newer == nil {
			t.Error("forgot what it had found")
		}
	})
}

func TestSlowCheck(t *testing.T) {
	u := fakes.NewUpdates(fakes.NewRelease(), nil)
	u.Slow = time.Minute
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
	u := fakes.NewUpdates(fakes.NewRelease(), nil)
	testUpdates(t, u, func(t *testing.T, a *App, asked func(int)) {
		t.Helper()
		asked(1)
		setCheck(t, a, true) // it already was
		asked(1)
		setCheck(t, a, false)
		if s := a.view(); s.Newer != nil || s.CheckUpdates || a.Update().Version != "" {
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
	if a.Update().Version != "" {
		t.Error("offers a version")
	}
}
