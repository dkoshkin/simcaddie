// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"log"
)

// menuLine is one line of the icon's menu. Without text it is a divider.
type menuLine struct {
	text    string
	checked bool
	choose  func() // nil for a line that is only there to read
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
	if version := t.App.NewVersion(); version != "" {
		lines = append(lines, menuLine{},
			menuLine{text: "Version " + version + " is available", choose: func() { t.open("settings") }})
	}
	return append(lines, menuLine{}, menuLine{text: "Quit", choose: t.Quit})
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
