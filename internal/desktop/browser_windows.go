// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"os/exec"

	"github.com/dkoshkin/simcaddie/internal/winapi"
)

// OpenBrowser opens a page in the default browser.
func OpenBrowser(url string) error {
	//nolint:gosec // The app's own page.
	return exec.Command(winapi.SystemFile("rundll32.exe"), "url.dll,FileProtocolHandler", url).Start()
}
