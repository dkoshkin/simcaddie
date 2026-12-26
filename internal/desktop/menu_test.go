// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"slices"
	"testing"
)

const (
	appURL     = "http://app/"
	statusPage = appURL + "#/status"
)

// fakeApp is always in one state.
type fakeApp struct {
	tip    string
	icon   Icon
	paused bool
}

func (a *fakeApp) TrayStatus() (tip string, icon Icon) { return a.tip, a.icon }
func (a *fakeApp) Paused() bool                        { return a.paused }
func (a *fakeApp) SetPaused(on bool)                   { a.paused = on }

func TestMenu(t *testing.T) {
	for _, app := range []*fakeApp{{tip: "Waiting for Pureplay"}, {tip: "Paused", paused: true}} {
		tray := Tray{App: app, Quit: func() {}}
		lines := tray.menuLines(menuLine{text: "Extra", choose: func() {}})
		got := make([]string, 0, len(lines))
		for _, l := range lines {
			got = append(got, l.text)
			if l.checked != (l.text == "Pause" && app.paused) {
				t.Errorf("%s: %q has checked %v", app.tip, l.text, l.checked)
			}
			if gray := l.text == app.tip || l.text == ""; gray != (l.choose == nil) {
				t.Errorf("%s: %q can be chosen: %v", app.tip, l.text, l.choose != nil)
			}
		}
		want := []string{app.tip, "", "Open status", "Commands", "Pause", "Extra", "", "Quit"}
		if !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestMenuChoices(t *testing.T) {
	app := &fakeApp{tip: "Ready"}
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
	choose("Commands")
	choose("Quit")
	if want := []string{statusPage, "http://app/#/commands", "quit"}; !slices.Equal(did, want) {
		t.Errorf("got %q, want %q", did, want)
	}
	for _, want := range []bool{true, false} {
		choose("Pause")
		if app.paused != want {
			t.Errorf("paused is %v, want %v", app.paused, want)
		}
	}
}
