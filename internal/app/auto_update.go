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
	autoAfter = 3 * 24 * time.Hour // that a release has been out, so that a bad one can be taken back
	autoRetry = 24 * time.Hour     // after an update failed, because it is a large download
)

// isOldEnough is whether a release can be installed without a click. A patch does not wait.
func isOldEnough(r *update.Release, now time.Time) bool {
	return r.IsPatch || !r.Published.IsZero() && now.Sub(r.Published) >= autoAfter
}

// isQuiet is whether nobody notices when simcaddie starts again. The caller holds a.mu.
func (a *App) isQuiet() bool {
	isPureplayClosed := a.game.link == linkSearching && a.game.isClosed
	isMicUsed := a.mic.source != "" || a.mic.isTested()
	return isPureplayClosed && !isMicUsed && !a.paused // a pause is not saved, so it would end
}

// mayAutoUpdate is whether the version that is offered can be installed now without a click. The caller
// holds a.mu.
func (a *App) mayAutoUpdate(now time.Time) bool {
	isOn := a.opts.Installer != nil && a.cfg.CheckUpdates && a.cfg.AutoUpdate
	if !isOn || a.newer == nil {
		return false
	}
	// Going back to an older release happens when the one after it was taken back.
	if tried := a.cfg.TriedUpdate; tried == a.newer.Version || update.IsNewer(tried, a.newer.Version) {
		return false
	}
	return isOldEnough(a.newer, now) && a.isQuiet()
}

// isAutoUpdateDue is whether to start doing that. The caller holds a.mu.
func (a *App) isAutoUpdateDue(now time.Time) bool {
	return !a.install.isRunning && !now.Before(a.install.retryAt) && a.mayAutoUpdate(now)
}

// startAutoUpdate asks for the latest release once more, because the one that is offered may have been
// taken back since. It is false when there is nothing to install after all.
func (a *App) startAutoUpdate(ctx context.Context) bool {
	a.mu.Lock()
	isDue := a.isAutoUpdateDue(time.Now())
	a.mu.Unlock()
	if !isDue {
		return false
	}
	found, err := a.opts.Updates.Latest(ctx)
	if err != nil && ctx.Err() == nil {
		log.Printf("check for updates: %v", err)
	}
	var start bool
	a.update(func() {
		if err != nil {
			a.install.retryAt = time.Now().Add(checkEvery)
			return
		}
		a.offer(found)
		if start = a.isAutoUpdateDue(time.Now()); start {
			a.install.isRunning, a.install.isAuto, a.install.percent, a.install.problem = true, true, 0, ""
		}
	})
	return start
}

func (a *App) setAutoUpdate(x *action) error {
	a.cfg.AutoUpdate = x.On
	a.save()
	return nil
}
