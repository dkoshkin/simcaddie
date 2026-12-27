// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package keys

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

const (
	launcher   = "Pureplay Launcher"
	unknownKey = "unknown key"

	gameWindow  = 7
	otherWindow = 8
)

// fakeScreen writes down the keys, and which window got them.
type fakeScreen struct {
	open     []window
	front    uintptr
	slow     time.Duration // to bring a window to the front
	asked    time.Time     // to do that, or zero
	refuses  bool          // to do that
	fails    int           // which send fails, counted from 1
	sent     []string
	received []uintptr
}

func (s *fakeScreen) windows() []window { return s.open }

func (s *fakeScreen) isFront(handle uintptr) bool {
	if !s.asked.IsZero() && !s.refuses && time.Since(s.asked) >= s.slow {
		s.front = gameWindow
	}
	return s.front == handle
}

func (s *fakeScreen) bringToFront(uintptr) { s.asked = time.Now() }

func (s *fakeScreen) send(k scanKey, up bool) error {
	what := "down "
	if up {
		what = "up "
	}
	for name, key := range scanKeys {
		if key == k {
			what += name
		}
	}
	s.sent = append(s.sent, what)
	s.received = append(s.received, s.front)
	if len(s.sent) == s.fails {
		return errors.New("blocked")
	}
	return nil
}

func TestPress(t *testing.T) {
	open := []window{{otherWindow, launcher}, {gameWindow, "Pureplay"}}
	all := []string{"down ctrl", "down m", "up m", "up ctrl"}
	for name, x := range map[string]struct {
		screen  fakeScreen
		key     string
		sent    []string
		problem string // in the error, or ""
	}{
		"in front":     {screen: fakeScreen{open: open, front: gameWindow}, sent: all},
		"behind":       {screen: fakeScreen{open: open, front: otherWindow}, sent: all},
		"slow":         {screen: fakeScreen{open: open, front: otherWindow, slow: 400 * time.Millisecond}, sent: all},
		"too slow":     {screen: fakeScreen{open: open, front: otherWindow, slow: time.Second}, problem: "click on Pureplay"},
		"stays behind": {screen: fakeScreen{open: open, front: otherWindow, refuses: true}, problem: "click on Pureplay"},
		"not running":  {screen: fakeScreen{open: open[:1], front: otherWindow}, problem: "cannot find"},
		"bad key":      {screen: fakeScreen{open: open, front: gameWindow}, key: "banana", problem: unknownKey},
		"second key fails": {
			screen: fakeScreen{open: open, front: gameWindow, fails: 2},
			sent:   []string{"down ctrl", "down m", "up ctrl"}, problem: "blocked",
		},
		"letting go fails": {
			screen: fakeScreen{open: open, front: gameWindow, fails: 3}, sent: all, problem: "blocked",
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := x.screen
				key := x.key
				if key == "" {
					key = "ctrl+m"
				}
				err := press(&s, key)
				if x.problem == "" && err != nil ||
					x.problem != "" && (err == nil || !strings.Contains(err.Error(), x.problem)) {
					t.Errorf("got %v, want %q", err, x.problem)
				}
				if !slices.Equal(s.sent, x.sent) {
					t.Errorf("sent %q, want %q", s.sent, x.sent)
				}
				for _, handle := range s.received {
					if handle != gameWindow {
						t.Errorf("a key went to window %d", handle)
					}
				}
			})
		})
	}
}
