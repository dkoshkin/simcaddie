// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"log"
	"time"

	"github.com/dkoshkin/simcaddie/internal/desktop"
	"github.com/dkoshkin/simcaddie/internal/update"
)

const checkEvery = time.Hour // for a newer version

// Updates finds newer versions of the app.
type Updates interface {
	// Latest gives a newer release, or nil. It can be slow, so call it without holding the lock.
	Latest(ctx context.Context) (*update.Release, error)
}

// runUpdates looks for a newer version now and then, while the player wants that.
func (a *App) runUpdates(ctx context.Context) {
	if a.opts.Updates == nil {
		return
	}
	for ctx.Err() == nil {
		a.mu.Lock()
		on := a.cfg.CheckUpdates
		a.checkChanged.clear() // this is already what it changed to
		a.mu.Unlock()
		var again <-chan time.Time
		if on {
			a.checkUpdates(ctx)
			again = time.After(checkEvery)
		}
		select {
		case <-ctx.Done():
		case <-a.checkChanged:
		case <-again:
		}
	}
}

// checkUpdates looks once. Being offline is not a problem for the player, so a failure is only logged.
func (a *App) checkUpdates(ctx context.Context) {
	found, err := a.opts.Updates.Latest(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("check for updates: %v", err)
		}
		return
	}
	a.update(func() { a.offer(found) })
}

// offer shows a version that was found, or nothing with nil. The caller holds a.mu.
func (a *App) offer(found *update.Release) {
	if !a.cfg.CheckUpdates {
		return // turned off meanwhile
	}
	if a.newer == nil || found == nil || a.newer.Version != found.Version {
		a.install.retryAt = time.Time{} // another version may work
	}
	a.newer = found
}

func (a *App) setCheckUpdates(x *action) error {
	if a.cfg.CheckUpdates == x.On {
		return nil
	}
	a.cfg.CheckUpdates = x.On
	a.newer = nil
	a.save()
	a.checkChanged.send()
	return nil
}

// Update is the newer version that is available, for the menu.
func (a *App) Update() desktop.Update {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.newer == nil {
		return desktop.Update{}
	}
	return desktop.Update{
		Version:    a.newer.Version,
		CanInstall: a.opts.Installer != nil,
		InRound:    a.game.isPlaying,
		IsRunning:  a.install.isRunning && !a.install.isAuto,
	}
}

// InstallUpdate does the same as the button in Settings, which also shows why it did not work.
func (a *App) InstallUpdate() {
	if err := a.act(&action{Do: "install"}); err != nil {
		log.Printf("update: %v", err)
	}
}
