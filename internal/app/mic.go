// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"log"
	"math"
	"time"
)

const (
	micTimeout = 3 * time.Second  // without audio, before the microphone counts as off
	micRetry   = 3 * time.Second  // after a microphone failed
	micTest    = 30 * time.Second // how long the microphone can be tested without Pureplay
	ownMic     = "pc"             // the audio source that is the PC's own microphone

	silentAfter = 2 * time.Second // of pure zeros, before saying that the microphone is silent
	micStarting = "Starting"      // the page looks for this text
	micWaiting  = "Waiting for Pureplay"
)

// Microphone reads the PC's own microphones.
type Microphone interface {
	List() []string
	// Record passes on what a microphone hears until ctx is done, and then returns nil. An empty
	// name is the default microphone.
	Record(ctx context.Context, name string, heard func(rate int, samples []float32) error) error
}

// micState is the microphone that is used now: the PC's own or the page's.
type micState struct {
	isOn      bool      // whether the PC's own microphone should be open
	testUntil time.Time // when the microphone test ends, or zero
	source    string    // who is feeding audio: ownMic, a browser session, or ""
	problem   string
	rate      int
	level     int // what the page shows, 0 to 10
	heardAt   time.Time
	soundAt   time.Time // last time the audio was not pure zeros
}

func (m *micState) isTested() bool { return !m.testUntil.IsZero() }

// isSilent is whether the audio has been pure zeros for a while.
func (m *micState) isSilent() bool { return m.heardAt.Sub(m.soundAt) > silentAfter }

// stop is for when no more audio comes from the source, because of a problem or with "".
func (m *micState) stop(problem string) { m.source, m.problem, m.level = "", problem, 0 }

// hear notes that audio came in, and says whether that changes what the page shows.
func (m *micState) hear(source string, rate int, power float64, now time.Time) (changed bool) {
	level := meterLevel(power)
	changed = m.source != source || m.rate != rate || m.problem != "" || m.level != level
	if m.source != source || m.rate != rate {
		m.soundAt = now
	}
	if power > 0 {
		m.soundAt = now
	}
	m.source, m.rate, m.problem, m.level, m.heardAt = source, rate, "", level, now
	return changed
}

// meterLevel is a level for the page, from 0 to 10, for the power of some audio.
func meterLevel(power float64) int {
	if power > 0 {
		return int(max(0, min(10, (10*math.Log10(power)+60)/5)))
	}
	return 0
}

// expireMic notices that no more audio comes in.
func (a *App) expireMic(now time.Time) bool {
	if a.mic.source == "" || now.Sub(a.mic.heardAt) <= micTimeout {
		return false
	}
	a.mic.source, a.mic.level = "", 0
	return true
}

func (a *App) expireMicTest(now time.Time) bool {
	if !a.mic.isTested() || now.Before(a.mic.testUntil) {
		return false
	}
	a.mic.testUntil = time.Time{}
	a.followPureplay()
	return true
}

// usesOwnMic is whether the PC's own microphone is chosen, and not the page's.
func (a *App) usesOwnMic() bool { return a.opts.Mic != nil && !a.cfg.Mic.Browser }

func (a *App) micWanted() bool {
	return a.usesOwnMic() && (a.game.link == linkConnected || a.mic.isTested())
}

// followPureplay has the PC's own microphone opened or closed, after something that it depends on
// may have changed. The caller holds a.mu.
func (a *App) followPureplay() {
	if a.game.link == linkConnected && a.mic.isTested() {
		a.mic.testUntil = time.Time{} // it stays open without the test
		a.newBook.send()              // what was said during the test is not a command
	}
	on := a.micWanted()
	if on == a.mic.isOn {
		return
	}
	a.mic.isOn = on
	a.mic.stop("")
	a.newBook.send() // or half a sentence from before would be joined to the next one
	a.micChanged.send()
}

// testMic opens the PC's own microphone for a while without Pureplay, or ends that.
func (a *App) testMic(x *action) error {
	a.mic.testUntil = time.Time{}
	if !x.On {
		return nil
	}
	if !a.usesOwnMic() {
		return errors.New("only this computer’s own microphone can be tested")
	}
	a.mic.testUntil = time.Now().Add(micTest)
	return nil
}

// waitsForPureplay is whether the PC's own microphone is closed until Pureplay connects.
func (a *App) waitsForPureplay() bool { return a.usesOwnMic() && !a.mic.isOn }

func (a *App) micStatus() status {
	switch {
	case a.waitsForPureplay():
		return status{Text: micWaiting}
	case a.mic.problem != "":
		return status{Text: a.mic.problem}
	case a.mic.source != "" && a.mic.isSilent():
		return status{Text: "On, but silent"}
	case a.mic.source != "":
		return status{OK: true, Text: "Listening"}
	case a.cfg.Mic.Browser || a.opts.Mic == nil:
		return status{Text: "Off"}
	}
	return status{Text: micStarting}
}

// runMic keeps the chosen microphone open while it is wanted, and tries again when it is unplugged.
func (a *App) runMic(ctx context.Context) {
	if a.opts.Mic == nil {
		return // the page's microphone is the only one
	}
	for ctx.Err() == nil {
		a.mu.Lock()
		name, on := a.cfg.Mic.Name, a.mic.isOn
		a.micChanged.clear() // this is already what it changed to
		a.mu.Unlock()
		var retry <-chan time.Time
		if on {
			changed, err := a.record(ctx, name)
			if err != nil {
				a.update(func() {
					if !a.mic.isOn {
						return // it was closed meanwhile
					}
					if a.mic.problem != err.Error() {
						log.Printf("microphone: %v", err)
					}
					a.mic.stop(err.Error())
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
