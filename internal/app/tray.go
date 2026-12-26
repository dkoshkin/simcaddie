// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"github.com/dkoshkin/simcaddie/internal/desktop"
)

// TrayStatus is the tooltip and icon next to the clock.
func (a *App) TrayStatus() (tip string, icon desktop.Icon) {
	a.mu.Lock()
	defer a.mu.Unlock()
	mic := a.micStatus()
	switch {
	case a.speechProblem != "":
		return a.speechProblem, desktop.Problem
	case a.paused:
		return "Paused", desktop.Idle
	case !mic.OK && mic.Text != micStarting && !a.waitsForPureplay():
		return "Microphone: " + mic.Text, desktop.Problem
	case a.game.link == linkApprove || a.game.link == linkRefused:
		return "Pureplay: " + a.linkStatus().Text, desktop.Problem
	case a.game.link != linkConnected:
		return micWaiting, desktop.Idle
	}
	return "Say “" + a.cfg.Wake + "”, then a command", desktop.Good
}

// Paused is whether commands are ignored for now.
func (a *App) Paused() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.paused
}

// SetPaused stops or starts listening for commands.
func (a *App) SetPaused(on bool) {
	a.update(func() { a.paused = on })
}
