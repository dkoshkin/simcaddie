// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"log"
	"time"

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
	isAuto    bool   // started by itself, and nobody clicked since
	percent   int    // of the download
	ready     string // the version that is downloaded and checked, or ""
	problem   string
	retryAt   time.Time // when it can start by itself again after a failure, or zero
}

type installView struct {
	Supported bool   `json:"supported"`
	Round     bool   `json:"round"` // being played, so it has to wait
	Running   bool   `json:"running"`
	Auto      bool   `json:"auto"` // running by itself, so a click still does something
	Percent   int    `json:"percent"`
	Ready     bool   `json:"ready"`
	Problem   string `json:"problem"`
}

func (a *App) installView() installView {
	return installView{
		Supported: a.opts.Installer != nil,
		Round:     a.game.isPlaying,
		Running:   a.install.isRunning,
		Auto:      a.install.isAuto,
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
	case a.install.isRunning && !a.install.isAuto:
		return nil
	case a.game.isPlaying:
		return errors.New("finish the round first")
	case a.install.isRunning:
		a.install.isAuto = false // from here on it is the player's
		return nil
	}
	a.install.isRunning, a.install.percent, a.install.problem = true, 0, ""
	a.installNow.send()
	return nil
}

func (a *App) runInstall(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.installNow:
		case <-a.autoUpdateNow:
			if !a.startAutoUpdate(ctx) {
				continue
			}
		}
		if release := a.download(ctx); release != nil && a.replace(ctx, release.Version) {
			return // still running, so that another click does nothing
		}
	}
}

// stopInstall ends an update that failed, or with nil one that has to wait for another click. After a
// failure it does not start by itself again right away. The caller holds a.mu.
func (a *App) stopInstall(err error) {
	a.install.isRunning, a.install.isAuto = false, false
	if err == nil {
		return
	}
	a.install.ready, a.install.problem = "", sentence(err.Error())
	wait := autoRetry
	if a.newer != nil && a.newer.IsPatch {
		wait = checkEvery
	}
	a.install.retryAt = time.Now().Add(wait)
}

// download gets the version that is offered, unless that was done before. It gives nil when there is
// nothing to install.
func (a *App) download(ctx context.Context) *update.Release {
	var release *update.Release
	var isReady bool
	a.update(func() {
		release = a.newer
		if release == nil {
			a.stopInstall(nil) // checking was turned off meanwhile
			return
		}
		isReady = a.install.ready == release.Version
		if !isReady {
			a.install.ready = "" // the same file is used for every version
		}
	})
	if release == nil || isReady {
		return release
	}
	log.Printf("update: downloading version %s", release.Version)
	err := a.opts.Installer.Download(ctx, release, func(percent int) {
		a.update(func() { a.install.percent = percent })
	})
	a.update(func() {
		if err != nil {
			a.stopInstall(err)
			return
		}
		a.install.ready, a.install.percent = release.Version, 100
	})
	if err != nil {
		return nil
	}
	return release
}

// mayReplace is whether nothing changed since the download began. The caller holds a.mu.
func (a *App) mayReplace(version string) bool {
	isOffered := a.newer != nil && a.newer.Version == version
	if !isOffered || a.game.isPlaying {
		return false
	}
	return !a.install.isAuto || a.mayAutoUpdate(time.Now())
}

// setTried saves which version is about to be installed. When that version does not work and the player
// puts this one back, it is then not installed by itself again. So an automatic update has to stop when
// this cannot be saved. The caller holds a.mu.
func (a *App) setTried(version string) error {
	before := a.cfg.TriedUpdate
	a.cfg.TriedUpdate = version
	a.save()
	if a.saveProblem == "" || !a.install.isAuto {
		return nil
	}
	a.cfg.TriedUpdate = before
	return errors.New("the settings could not be saved")
}

// replace is false when the update failed or has to wait for another click.
func (a *App) replace(ctx context.Context, version string) bool {
	a.replacing <- struct{}{}
	defer func() { <-a.replacing }()
	if ctx.Err() != nil {
		return false // the player quit
	}
	var triedBefore string
	var isGoing bool
	a.update(func() {
		triedBefore = a.cfg.TriedUpdate
		if !a.mayReplace(version) {
			a.stopInstall(nil)
			return
		}
		if err := a.setTried(version); err != nil {
			a.stopInstall(err)
			return
		}
		isGoing = true
	})
	if !isGoing {
		return false
	}
	if err := a.opts.Installer.Replace(); err != nil {
		a.update(func() {
			a.cfg.TriedUpdate = triedBefore // this version never ran
			a.save()
			a.stopInstall(err)
		})
		return false
	}
	log.Print("update: installed, so starting again")
	a.opts.Restart()
	return true
}

// FinishInstall waits for a program that is being replaced. Ending halfway could leave none. Call it
// after the ctx of Run is done, so that no other one starts.
func (a *App) FinishInstall() {
	a.replacing <- struct{}{}
	<-a.replacing
}
