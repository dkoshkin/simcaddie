// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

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
	cmd := exec.Command(program, url) //nolint:gosec // The app's own page.
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }() // or a dead process stays behind each time
	return nil
}
