// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package fakes

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/dkoshkin/simcaddie/internal/update"
)

// NewRelease is a version to offer.
func NewRelease() *update.Release {
	return &update.Release{
		Version:  "0.2.0",
		URL:      "https://github.com/dkoshkin/simcaddie/releases/tag/v0.2.0",
		Breaking: []string{}, Features: []string{"Aim"}, Fixes: []string{"Sounds"},
	}
}

// Updates stands in for the releases on GitHub.
type Updates struct {
	Slow time.Duration // an answer takes

	mu    sync.Mutex
	found *update.Release
	err   error
	asked int
}

// NewUpdates answers with this release, or with this error.
func NewUpdates(found *update.Release, err error) *Updates {
	return &Updates{found: found, err: err}
}

// Latest gives the answer that was set when it was asked.
func (u *Updates) Latest(ctx context.Context) (*update.Release, error) {
	u.mu.Lock()
	u.asked++
	found, err := u.found, u.err
	u.mu.Unlock()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(u.Slow):
		return found, err
	}
}

// Set changes the answer.
func (u *Updates) Set(found *update.Release, err error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.found, u.err = found, err
}

// Asked is how often the app looked.
func (u *Updates) Asked() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.asked
}

// What an Installer did. A download also has the version.
const (
	Downloaded    = "download "
	Replaced      = "replace"
	Undone        = "undo"
	DeletedBackup = "delete backup"
	DeletedTemp   = "delete temp"
)

// Installer writes down what it was told to do, and installs nothing.
type Installer struct {
	SlowDownload, SlowReplace   time.Duration
	DownloadError, ReplaceError error
	OnUndo                      func() error // or nil

	mu  sync.Mutex
	did []string
}

// Note adds something to what it did.
func (i *Installer) Note(what string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.did = append(i.did, what)
}

// Did is everything so far.
func (i *Installer) Did() []string {
	i.mu.Lock()
	defer i.mu.Unlock()
	return slices.Clone(i.did)
}

// Download gets to 40 percent and then waits.
func (i *Installer) Download(_ context.Context, r *update.Release, progress func(int)) error {
	i.Note(Downloaded + r.Version)
	progress(40)
	time.Sleep(i.SlowDownload)
	return i.DownloadError
}

// Replace is where the new program would take the place of the old one.
func (i *Installer) Replace() error {
	i.Note(Replaced)
	time.Sleep(i.SlowReplace)
	return i.ReplaceError
}

// Undo is where the old program would come back.
func (i *Installer) Undo() error {
	i.Note(Undone)
	if i.OnUndo == nil {
		return nil
	}
	return i.OnUndo()
}

// DeleteBackup is where the old program would be deleted.
func (i *Installer) DeleteBackup() { i.Note(DeletedBackup) }

// DeleteTemp is where an unfinished download would be deleted.
func (i *Installer) DeleteTemp() { i.Note(DeletedTemp) }
