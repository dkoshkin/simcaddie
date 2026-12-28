// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package desktop is the app's place on the desktop.
package desktop

import (
	"context"
	"time"
)

const statusCheck = 300 * time.Millisecond // how often to look whether the icon has to change

// Icon is which icon the tray shows.
type Icon int

const (
	// Idle is for when the app is not listening, or is waiting for something ordinary.
	Idle Icon = iota
	// Good is for when it is ready for a command.
	Good
	// Problem is for when the player has to do something.
	Problem
)

// TrayApp is what the icon and its menu need from the app.
type TrayApp interface {
	TrayStatus() (tip string, icon Icon)
	Paused() bool
	SetPaused(on bool)
	Update() Update
	InstallUpdate()
}

// Update is a newer version of the app.
type Update struct {
	Version    string // or "" when there is none
	CanInstall bool   // here, and not only by downloading it
	InRound    bool   // so it has to wait
	IsRunning  bool   // the player already chose it
}

// Tray is the icon next to the clock, or in a Mac's menu bar.
type Tray struct {
	App  TrayApp
	URL  string // of the web page
	Quit func()

	openURL func(url string) error // OpenBrowser, except in tests
}

// trayStatus is what the icon shows.
type trayStatus struct {
	tip  string
	icon Icon
}

func (t *Tray) status() trayStatus {
	tip, icon := t.App.TrayStatus()
	return trayStatus{tip: tip, icon: icon}
}

// watchStatus calls show each time the status is not the one shown last, until ctx is done.
func (t *Tray) watchStatus(ctx context.Context, shown trayStatus, show func(trayStatus)) {
	check := time.NewTicker(statusCheck)
	defer check.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-check.C:
			if now := t.status(); now != shown {
				shown = now
				show(now)
			}
		}
	}
}
