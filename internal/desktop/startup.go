// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"sync"

	"github.com/dkoshkin/simcaddie/internal/config"
)

// StartupList is the system's list of programs to start when the player logs in.
type StartupList interface {
	// Get gives the command of an entry, or "" when there is no such entry.
	Get(name string) (command string, err error)
	Set(name, command string) error
	Delete(name string) error
}

// Startup is the app's own entry in that list.
type Startup struct {
	mu      sync.Mutex // or Refresh could bring back an entry that was just deleted
	list    StartupList
	command string
}

// NewStartup is for the program at a path.
func NewStartup(list StartupList, exe string) *Startup {
	return &Startup{list: list, command: `"` + exe + `" -background`}
}

// On is whether the app starts by itself.
func (s *Startup) On() (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	command, err := s.list.Get(config.Name)
	return command != "", err
}

// Set makes the app start by itself, or no longer.
func (s *Startup) Set(on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if on {
		return s.list.Set(config.Name, s.command)
	}
	if command, err := s.list.Get(config.Name); err != nil || command == "" {
		return err
	}
	return s.list.Delete(config.Name)
}

// Refresh points an entry for another copy of the app, or for its old name, at this one. It never
// adds one for a player who has none.
func (s *Startup) Refresh() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, err := s.list.Get(config.OldName)
	if err != nil {
		return err
	}
	command, err := s.list.Get(config.Name)
	if err != nil {
		return err
	}
	if (command != "" || old != "") && command != s.command {
		if err := s.list.Set(config.Name, s.command); err != nil {
			return err
		}
	}
	if old == "" {
		return nil
	}
	return s.list.Delete(config.OldName)
}
