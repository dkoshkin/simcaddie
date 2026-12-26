// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package desktop is the app's place on the desktop.
package desktop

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
	NewVersion() string // that is available, or ""
}

// Tray is the icon next to the clock, or in a Mac's menu bar.
type Tray struct {
	App  TrayApp
	URL  string // of the web page
	Quit func()

	openURL func(url string) error // OpenBrowser, except in tests
}
