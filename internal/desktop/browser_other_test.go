// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dkoshkin/simcaddie/test/helpers"
)

// TestOpenBrowser opens a page from the menu, with a fake of the program that finds the browser.
func TestOpenBrowser(t *testing.T) {
	dir := t.TempDir()
	opened := filepath.Join(dir, "opened")
	t.Setenv("OPENED", opened)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, name := range []string{"open", "xdg-open"} { // on a Mac, and on Linux
		script := []byte("#!/bin/sh\nprintf %s \"$1\" >\"$OPENED.part\" && mv \"$OPENED.part\" \"$OPENED\"\n")
		//nolint:gosec // It has to be a program.
		if err := os.WriteFile(filepath.Join(dir, name), script, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	tray := Tray{URL: appURL}
	tray.open("status")
	var got []byte
	helpers.Until(t, 10*time.Second, "a page opened", func() (ok bool) {
		var err error
		got, err = os.ReadFile(opened) //nolint:gosec // Made by the script above.
		return err == nil
	})
	if string(got) != statusPage {
		t.Errorf("opened %q, want %q", got, statusPage)
	}
}

func TestNoBrowser(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if err := OpenBrowser(appURL); err == nil {
		t.Error("no error without a program to open the page")
	}
	out := helpers.CaptureLog(t)
	tray := Tray{URL: appURL}
	tray.open("status")
	if !strings.Contains(out.String(), "open page: ") {
		t.Errorf("logged %q", out.String())
	}
}
