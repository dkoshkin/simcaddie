// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"log"
)

// menuLine is one line of the icon's menu. Without text it is a divider.
type menuLine struct {
	text     string
	checked  bool
	isMarked bool   // with a yellow dot, where the system can show one
	choose   func() // nil for a line that is only there to read
}

// menuLines is what the menu shows now.
func (t *Tray) menuLines() []menuLine {
	tip, _ := t.App.TrayStatus()
	paused := t.App.Paused()
	lines := []menuLine{
		{text: tip},
		{},
		{text: "Open status", choose: func() { t.open("status") }},
		{text: "Pause", checked: paused, choose: func() { t.App.SetPaused(!paused) }},
	}
	if u := t.App.Update(); u.Version != "" {
		lines = append(lines, menuLine{}, t.updateLine(u))
	}
	return append(lines, menuLine{}, menuLine{text: "Quit", choose: t.Quit})
}

// updateLine is for a newer version. Settings shows how installing it is going.
func (t *Tray) updateLine(u Update) menuLine {
	settings := func() { t.open("settings/updates") }
	switch {
	case !u.CanInstall:
		return menuLine{text: "Version " + u.Version + " is available", choose: settings}
	case u.IsRunning:
		return menuLine{text: "Updating to " + u.Version}
	case u.InRound:
		return menuLine{text: "Update to " + u.Version + " after the round"}
	}
	return menuLine{
		text: "Update to " + u.Version + " and restart", isMarked: true,
		choose: func() { t.App.InstallUpdate(); settings() },
	}
}

// open shows one of the pages.
func (t *Tray) open(page string) {
	open := t.openURL
	if open == nil {
		open = OpenBrowser
	}
	if err := open(t.URL + "#/" + page); err != nil {
		log.Printf("open page: %v", err)
	}
}
