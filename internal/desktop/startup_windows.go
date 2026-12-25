// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/dkoshkin/simcaddie/internal/config"
)

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

// reg runs Windows' own registry tool.
func reg(args ...string) error {
	//nolint:gosec // Only called with the arguments below.
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "reg.exe"), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}

// startsWithWindows asks the registry each time, because the player can also change it there.
func startsWithWindows() bool { return reg("query", runKey, "/v", config.Name) == nil }

// renameStartup moves Start with Windows over to the new name and program.
func renameStartup() {
	if reg("query", runKey, "/v", config.OldName) == nil && setStartsWithWindows(true) == nil {
		if err := reg("delete", runKey, "/v", config.OldName, "/f"); err != nil {
			log.Printf("start with Windows: %v", err)
		}
	}
}

func setStartsWithWindows(on bool) error {
	if !on {
		return reg("delete", runKey, "/v", config.Name, "/f")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return reg("add", runKey, "/v", config.Name, "/t", "REG_SZ", "/d", `"`+exe+`" -background`, "/f")
}
