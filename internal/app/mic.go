// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"log"
	"time"
)

const micRetry = 3 * time.Second // after a microphone failed

// Microphone reads the PC's own microphones.
type Microphone interface {
	List() []string
	// Record passes on what a microphone hears until ctx is done, and then returns nil. An empty
	// name is the default microphone.
	Record(ctx context.Context, name string, heard func(rate int, samples []float32) error) error
}

// runMic keeps the chosen microphone open, and tries again when it is unplugged.
func (a *App) runMic(ctx context.Context) {
	if a.opts.Mic == nil {
		return // the page's microphone is the only one
	}
	for ctx.Err() == nil {
		a.mu.Lock()
		mic := a.cfg.Mic
		a.mu.Unlock()
		var retry <-chan time.Time
		if !mic.Browser {
			changed, err := a.record(ctx, mic.Name)
			if err != nil {
				a.update(func() {
					if a.micProblem != err.Error() {
						log.Printf("microphone: %v", err)
					}
					a.micSource, a.micProblem, a.level = "", err.Error(), 0
				})
			}
			if changed {
				continue
			}
			retry = time.After(micRetry)
		}
		select {
		case <-ctx.Done():
		case <-a.micChanged:
		case <-retry:
		}
	}
}

// record listens to one microphone until it fails, another one is chosen, or ctx is done.
func (a *App) record(ctx context.Context, name string) (changed bool, err error) {
	ctx, stop := context.WithCancel(ctx)
	watching := make(chan struct{})
	go func() {
		defer close(watching)
		select {
		case <-ctx.Done():
		case <-a.micChanged:
			changed = true
			stop()
		}
	}()
	err = a.opts.Mic.Record(ctx, name, func(rate int, samples []float32) error {
		return a.hear("windows", rate, samples, time.Now())
	})
	stop()
	<-watching
	return changed, err
}
