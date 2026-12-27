// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"log"
	"os/exec"

	"github.com/dkoshkin/simcaddie/internal/app"
	"github.com/dkoshkin/simcaddie/internal/update"
)

// installer is what an update needs besides the app's part.
type installer interface {
	app.Installer
	DeleteTemp()
	Undo() error // puts the old program back
}

var _ installer = (*update.Installer)(nil)

// startAgain starts the program that an update put in place of this one, with the same options. When
// it cannot be started, the old one gets its place back and is started. This program has to end
// afterwards.
func startAgain(s *settings, exe, dir string, args []string) error {
	if !s.background {
		args = append([]string{"-background"}, args...) // the page is already open
	}
	err := start(exe, dir, args)
	if err == nil {
		return nil
	}
	log.Printf("start the new version: %v", err)
	if undoErr := s.installer.Undo(); undoErr != nil {
		return errors.Join(err, undoErr)
	}
	return start(exe, dir, args)
}

func start(exe, dir string, args []string) error {
	cmd := exec.Command(exe, args...) //nolint:gosec // This program's own path and options.
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
