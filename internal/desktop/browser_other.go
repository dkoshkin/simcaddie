// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

// Package desktop is the app's place on the desktop.
package desktop

import (
	"os/exec"
	"runtime"
)

// OpenBrowser opens a page in the default browser.
func OpenBrowser(url string) error {
	program := "xdg-open"
	if runtime.GOOS == "darwin" {
		program = "open"
	}
	return exec.Command(program, url).Start() //nolint:gosec // The app's own page.
}
