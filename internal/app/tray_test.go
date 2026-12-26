// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"testing"
	"time"

	"github.com/dkoshkin/simcaddie/internal/desktop"
	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

func TestTrayStatus(t *testing.T) {
	a, _ := newTestApp(t)
	a.opts.Mic = &fakeMic{}
	h := gameHandler{a}
	is := func(tip string, icon desktop.Icon) {
		t.Helper()
		if gotTip, gotIcon := a.TrayStatus(); gotTip != tip || gotIcon != icon {
			t.Errorf("got %q, %v, want %q, %v", gotTip, gotIcon, tip, icon)
		}
	}
	is("Waiting for Pureplay", desktop.Idle)
	h.Approving()
	is("Pureplay: Approve this app in Pureplay", desktop.Problem)
	h.Disconnected(pureplay.Disconnect{Refused: true})
	is("Pureplay: Not approved", desktop.Problem)
	h.Connected("token", true)
	is("Say “jupiter”, then a command", desktop.Good)

	a.SetPaused(true)
	is("Paused", desktop.Idle)
	if !a.Paused() {
		t.Error("not paused")
	}
	a.SetPaused(false)

	a.update(func() { a.micProblem = "Headset is unplugged" })
	is("Microphone: Headset is unplugged", desktop.Problem)
	if err := a.hear("windows", 48000, []float32{0.1}, time.Now()); err != nil {
		t.Fatal(err)
	}
	is("Say “jupiter”, then a command", desktop.Good)
	a.update(func() { a.speechProblem = "Speech recognition could not start" })
	is("Speech recognition could not start", desktop.Problem)
}
