// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"log"
)

// menuLine is one line of the Mac's menu. Without text it is a divider.
type menuLine struct {
	text    string
	checked bool
	choose  func() // nil for a line that is only there to read
}

// menuLines is what the menu shows now. Windows has its own, with Start with Windows.
func (t *Tray) menuLines() []menuLine {
	tip, _ := t.App.TrayStatus()
	paused := t.App.Paused()
	return []menuLine{
		{text: tip},
		{},
		{text: "Open status", choose: t.openStatus},
		{text: "Commands", choose: func() { t.open("#/commands") }},
		{text: "Pause", checked: paused, choose: func() { t.App.SetPaused(!paused) }},
		{},
		{text: "Quit", choose: t.Quit},
	}
}

func (t *Tray) openStatus() { t.open("#/status") }

func (t *Tray) open(page string) {
	open := t.openURL
	if open == nil {
		open = OpenBrowser
	}
	if err := open(t.URL + page); err != nil {
		log.Printf("open page: %v", err)
	}
}
