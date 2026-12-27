// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"log"

	"github.com/dkoshkin/simcaddie/internal/phrases"
	"github.com/dkoshkin/simcaddie/internal/update"
)

// Installer puts a newer version in the place of the running one. All of it can be slow, so call it
// without holding the lock. Its errors are for the player.
type Installer interface {
	Download(ctx context.Context, r *update.Release, progress func(percent int)) error
	Replace() error
	// DeleteBackup deletes the version from before the last update.
	DeleteBackup()
}

// install is how an update is going.
type install struct {
	isRunning bool
	percent   int    // of the download
	ready     string // the version that is downloaded and checked, or ""
	problem   string
}

type installView struct {
	Supported bool   `json:"supported"`
	Round     bool   `json:"round"` // being played, so it has to wait
	Running   bool   `json:"running"`
	Percent   int    `json:"percent"`
	Ready     bool   `json:"ready"`
	Problem   string `json:"problem"`
}

func (a *App) installView() installView {
	return installView{
		Supported: a.opts.Installer != nil,
		Round:     a.game.isPlaying,
		Running:   a.install.isRunning,
		Percent:   a.install.percent,
		Ready:     a.newer != nil && a.install.ready == a.newer.Version,
		Problem:   a.install.problem,
	}
}

// installUpdate only wakes runInstall. The page cannot say what to install.
func (a *App) installUpdate(*action) error {
	switch {
	case a.opts.Installer == nil || a.newer == nil:
		return errors.New("there is no update to install")
	case a.install.isRunning:
		return nil
	case a.game.isPlaying:
		return errors.New("finish the round first")
	}
	a.install.isRunning, a.install.percent, a.install.problem = true, 0, ""
	poke(a.installNow)
	return nil
}

func (a *App) runInstall(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.installNow:
		}
		replaced, err := a.installNewer(ctx)
		if replaced {
			return // still running, so that another click does nothing
		}
		a.update(func() {
			a.install.isRunning = false
			if err != nil {
				a.install.ready, a.install.problem = "", phrases.Sentence(err.Error())+"."
			}
		})
	}
}

// installNewer is false without an error when the update has to wait for another click.
func (a *App) installNewer(ctx context.Context) (replaced bool, err error) {
	a.mu.Lock()
	release, ready := a.newer, a.install.ready
	a.mu.Unlock()
	if release == nil {
		return false, nil // checking was turned off meanwhile
	}
	if ready != release.Version {
		log.Printf("update: downloading version %s", release.Version)
		a.update(func() { a.install.ready = "" }) // the same file is used for every version
		err := a.opts.Installer.Download(ctx, release, func(percent int) {
			a.update(func() { a.install.percent = percent })
		})
		if err != nil {
			return false, err
		}
	}
	var mustWait bool
	a.update(func() {
		a.install.ready, a.install.percent = release.Version, 100
		isOffered := a.newer != nil && a.newer.Version == release.Version
		mustWait = a.game.isPlaying || !isOffered
	})
	if mustWait {
		return false, nil
	}
	return a.replace(ctx)
}

func (a *App) replace(ctx context.Context) (replaced bool, err error) {
	a.replacing <- struct{}{}
	defer func() { <-a.replacing }()
	if ctx.Err() != nil {
		return false, nil // the player quit
	}
	if err := a.opts.Installer.Replace(); err != nil {
		return false, err
	}
	log.Print("update: installed, so starting again")
	a.opts.Restart()
	return true, nil
}

// FinishInstall waits for a program that is being replaced. Ending halfway could leave none. Call it
// after the ctx of Run is done, so that no other one starts.
func (a *App) FinishInstall() {
	a.replacing <- struct{}{}
	<-a.replacing
}
