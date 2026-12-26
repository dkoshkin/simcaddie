// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
)

// OpenBrowser opens a page in the default browser.
func OpenBrowser(url string) error {
	program := filepath.Join(os.Getenv("SystemRoot"), "System32", "rundll32.exe")
	return exec.Command(program, "url.dll,FileProtocolHandler", url).Start() //nolint:gosec // The app's own page.
}
