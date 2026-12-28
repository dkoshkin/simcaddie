// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"slices"
	"testing"
)

const (
	ready        = "Ready"
	appURL       = "http://app/"
	statusPage   = appURL + "#/status"
	settingsPage = appURL + "#/settings"
	newer        = "0.2.0"
	updateLine   = "Version 0.2.0 is available"
	installLine  = "Update to 0.2.0 and restart"
)

// fakeApp is always in one state.
type fakeApp struct {
	tip       string
	icon      Icon
	paused    bool
	newer     Update
	installed int
}

func (a *fakeApp) TrayStatus() (tip string, icon Icon) { return a.tip, a.icon }
func (a *fakeApp) Paused() bool                        { return a.paused }
func (a *fakeApp) SetPaused(on bool)                   { a.paused = on }
func (a *fakeApp) Update() Update                      { return a.newer }
func (a *fakeApp) InstallUpdate()                      { a.installed++ }

func TestMenu(t *testing.T) {
	for _, x := range []struct {
		app            *fakeApp
		update         string // the line for it
		isGray, isMark bool
	}{
		{app: &fakeApp{tip: "Waiting for Pureplay"}},
		{app: &fakeApp{tip: "Paused", paused: true}},
		{app: &fakeApp{tip: ready, newer: Update{Version: newer}}, update: updateLine},
		{app: &fakeApp{tip: ready, newer: Update{Version: newer, InRound: true}}, update: updateLine},
		{
			app:    &fakeApp{tip: ready, newer: Update{Version: newer, CanInstall: true}},
			update: installLine, isMark: true,
		},
		{
			app:    &fakeApp{tip: ready, newer: Update{Version: newer, CanInstall: true, InRound: true}},
			update: "Update to 0.2.0 after the round", isGray: true,
		},
		{
			app:    &fakeApp{tip: ready, newer: Update{Version: newer, CanInstall: true, IsRunning: true}},
			update: "Updating to 0.2.0", isGray: true,
		},
	} {
		tray := Tray{App: x.app, Quit: func() {}}
		lines := tray.menuLines()
		got := make([]string, 0, len(lines))
		for _, l := range lines {
			got = append(got, l.text)
			if l.checked != (l.text == "Pause" && x.app.paused) {
				t.Errorf("%s: %q has checked %v", x.app.tip, l.text, l.checked)
			}
			isUpdate := l.text != "" && l.text == x.update
			if l.isMarked != (isUpdate && x.isMark) {
				t.Errorf("%q has a mark: %v", l.text, l.isMarked)
			}
			gray := l.text == x.app.tip || l.text == "" || isUpdate && x.isGray
			if gray != (l.choose == nil) {
				t.Errorf("%s: %q can be chosen: %v", x.app.tip, l.text, l.choose != nil)
			}
		}
		want := []string{x.app.tip, "", "Open status", "Pause", "", "Quit"}
		if x.update != "" {
			want = slices.Insert(want, 4, "", x.update)
		}
		if !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestMenuChoices(t *testing.T) {
	app := &fakeApp{tip: ready, newer: Update{Version: newer}}
	var did []string
	tray := Tray{
		App: app, URL: appURL,
		Quit:    func() { did = append(did, "quit") },
		openURL: func(url string) error { did = append(did, url); return nil },
	}
	choose := func(text string) {
		t.Helper()
		lines := tray.menuLines()
		i := slices.IndexFunc(lines, func(l menuLine) bool { return l.text == text })
		if i < 0 {
			t.Fatalf("no %q in the menu", text)
		}
		lines[i].choose()
	}
	choose("Open status")
	choose(updateLine)
	if app.installed != 0 {
		t.Error("installs what it only offers")
	}
	app.newer.CanInstall = true
	choose(installLine)
	if app.installed != 1 {
		t.Errorf("installed %d times", app.installed)
	}
	choose("Quit")
	if want := []string{statusPage, settingsPage, settingsPage, "quit"}; !slices.Equal(did, want) {
		t.Errorf("got %q, want %q", did, want)
	}
	for _, want := range []bool{true, false} {
		choose("Pause")
		if app.paused != want {
			t.Errorf("paused is %v, want %v", app.paused, want)
		}
	}
}
