// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// timedApp gets ready a second after it started, and connects a second later.
type timedApp struct {
	fakeApp
	started time.Time
}

func (a *timedApp) TrayStatus() (tip string, icon Icon) {
	switch age := time.Since(a.started); {
	case age < time.Second:
		return "Starting", Idle
	case age < 2*time.Second:
		return ready, Idle
	}
	return ready, Good
}

func TestWatchStatus(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tray := Tray{App: &timedApp{started: time.Now()}}
		ctx, stop := context.WithTimeout(t.Context(), time.Minute)
		defer stop()
		var got []trayStatus
		tray.watchStatus(ctx, tray.status(), func(s trayStatus) { got = append(got, s) })
		if want := []trayStatus{{ready, Idle}, {ready, Good}}; !slices.Equal(got, want) {
			t.Errorf("showed %+v, want %+v", got, want)
		}
	})
}
