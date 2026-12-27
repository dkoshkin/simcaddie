// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"log"
	"time"

	"github.com/dkoshkin/simcaddie/internal/update"
)

const (
	checkEvery = 24 * time.Hour // for a newer version
	checkRetry = time.Hour      // after a check that failed
)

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
		select {
		case <-a.checkChanged: // this is already what it changed to
		default:
		}
		a.mu.Unlock()
		var again <-chan time.Time
		if on {
			again = time.After(a.checkUpdates(ctx))
		}
		select {
		case <-ctx.Done():
		case <-a.checkChanged:
		case <-again:
		}
	}
}

// checkUpdates gives how long to wait before the next check. Being offline is not a problem for
// the player, so a failure is only logged.
func (a *App) checkUpdates(ctx context.Context) time.Duration {
	found, err := a.opts.Updates.Latest(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("check for updates: %v", err)
		}
		return checkRetry
	}
	a.update(func() {
		if a.cfg.CheckUpdates { // it may have been turned off meanwhile
			a.newer = found
		}
	})
	return checkEvery
}

func (a *App) setCheckUpdates(x *action) error {
	if a.cfg.CheckUpdates == x.On {
		return nil
	}
	a.cfg.CheckUpdates = x.On
	a.newer = nil
	a.save()
	poke(a.checkChanged)
	return nil
}

// NewVersion is the newer version that is available, or "".
func (a *App) NewVersion() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.newer == nil {
		return ""
	}
	return a.newer.Version
}
