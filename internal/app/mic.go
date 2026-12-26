// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"log"
	"time"
)

const (
	micRetry = 3 * time.Second  // after a microphone failed
	micTest  = 30 * time.Second // how long the microphone can be tested without Pureplay
	ownMic   = "pc"             // the audio source that is the PC's own microphone
)

// Microphone reads the PC's own microphones.
type Microphone interface {
	List() []string
	// Record passes on what a microphone hears until ctx is done, and then returns nil. An empty
	// name is the default microphone.
	Record(ctx context.Context, name string, heard func(rate int, samples []float32) error) error
}

// usesOwnMic is whether the PC's own microphone is chosen, and not the page's.
func (a *App) usesOwnMic() bool { return a.opts.Mic != nil && !a.cfg.Mic.Browser }

func (a *App) micWanted() bool {
	return a.usesOwnMic() && (a.game.link == linkConnected || !a.testUntil.IsZero())
}

// followPureplay has the PC's own microphone opened or closed, after something that it depends on
// may have changed. The caller holds a.mu.
func (a *App) followPureplay() {
	if a.game.link == linkConnected && !a.testUntil.IsZero() {
		a.testUntil = time.Time{} // it stays open without the test
		poke(a.newBook)           // what was said during the test is not a command
	}
	on := a.micWanted()
	if on == a.micOn {
		return
	}
	a.micOn = on
	a.micSource, a.micProblem, a.level = "", "", 0
	poke(a.newBook) // or half a sentence from before would be joined to the next one
	poke(a.micChanged)
}

// testMic opens the PC's own microphone for a while without Pureplay, or ends that.
func (a *App) testMic(x *action) error {
	a.testUntil = time.Time{}
	if !x.On {
		return nil
	}
	if !a.usesOwnMic() {
		return errors.New("only this computer's own microphone can be tested")
	}
	a.testUntil = time.Now().Add(micTest)
	return nil
}

// runMic keeps the chosen microphone open while it is wanted, and tries again when it is unplugged.
func (a *App) runMic(ctx context.Context) {
	if a.opts.Mic == nil {
		return // the page's microphone is the only one
	}
	for ctx.Err() == nil {
		a.mu.Lock()
		name, on := a.cfg.Mic.Name, a.micOn
		select {
		case <-a.micChanged: // this is already what it changed to
		default:
		}
		a.mu.Unlock()
		var retry <-chan time.Time
		if on {
			changed, err := a.record(ctx, name)
			if err != nil {
				a.update(func() {
					if !a.micOn {
						return // it was closed meanwhile
					}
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
		return a.hear(ownMic, rate, samples, time.Now())
	})
	stop()
	<-watching
	return changed, err
}
