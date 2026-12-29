// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"time"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

const (
	repeatFor   = 5 * time.Second // to start the next command
	longestLead = 0.35            // seconds of something unknown before it; anything longer is other talk
)

// repeat is the time after some commands in which they need no wake word.
type repeat struct {
	until  time.Time // zero when there is none
	isOver bool      // a sentence that started in time can still end
	player int
	shot   string
}

// startRepeat lets the next command do without the wake word.
func (a *App) startRepeat(now time.Time) {
	a.repeat = repeat{until: now.Add(repeatFor), player: a.game.active, shot: a.game.shot}
}

func (a *App) stopRepeat() { a.repeat = repeat{} }

// checkRepeat ends the time once the shot it was for is not the one being set up. It runs after every change.
func (a *App) checkRepeat() {
	if a.paused || a.game.link != linkConnected || a.repeat.player != a.game.active || a.repeat.shot != a.game.shot {
		a.stopRepeat()
	}
}

// expireRepeat is for the page. Whether a sentence was in time depends on when it started.
func (a *App) expireRepeat(now time.Time) bool {
	if !a.isRepeating() || !now.After(a.repeat.until) {
		return false
	}
	a.repeat.isOver = true
	return true
}

func (a *App) isRepeating() bool { return !a.repeat.until.IsZero() && !a.repeat.isOver }

// heardRepeat takes a sentence without the wake word, which ended now. Only a command that can be repeated
// counts. Anything else is room talk: not kept or logged.
func (a *App) heardRepeat(words []phrases.Word, now time.Time) {
	said := phrases.TrimNoise(words)
	if a.repeat.until.IsZero() || len(said) == 0 {
		return
	}
	took := time.Duration((said[len(said)-1].End - said[0].Start) * float64(time.Second))
	if now.Add(-took).After(a.repeat.until) || unknownTime(words[:len(words)-len(said)]) > longestLead {
		return
	}
	if cmd, ok := a.book.Find(said); ok && cmd.Do.CanRepeat() {
		a.answer(said, now)
	}
}
