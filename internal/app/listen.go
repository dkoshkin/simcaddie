// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

const (
	minConfidence = 0.6             // the least sure word of a command
	followUp      = 5 * time.Second // to finish after saying only the wake word
	longestNoise  = 0.6             // seconds after the wake word; anything longer is other talk
)

type audioChunk struct {
	source  string
	rate    int
	samples []int16
}

// hear takes the next stretch of audio from a source.
func (a *App) hear(source string, rate int, samples []float32, now time.Time) error {
	if rate < 8000 || rate > 192000 {
		return fmt.Errorf("unsupported sample rate %d", rate)
	}
	pcm, power := toPCM(samples)
	a.mu.Lock()
	defer a.mu.Unlock()
	if source == ownMic && !a.mic.isOn {
		return nil // the last bit before it closed
	}
	if a.mic.hear(source, rate, power, now) {
		a.changed()
	}
	if a.known == nil {
		return nil // the speech engine is still starting
	}
	select {
	case a.audioIn <- audioChunk{source: source, rate: rate, samples: pcm}:
	default:
		log.Print("speech: this PC is too busy to keep up, so some audio was skipped")
	}
	return nil
}

// toPCM converts audio for the speech engine. The power is 0 for pure zeros, and 1 at the loudest.
func toPCM(samples []float32) (pcm []int16, power float64) {
	pcm = make([]int16, len(samples))
	for i, v := range samples {
		pcm[i] = int16(max(-1, min(1, v)) * 32767)
		power += float64(v) * float64(v)
	}
	return pcm, power / float64(max(1, len(samples)))
}

// heard takes one recognized sentence. The caller holds a.mu.
func (a *App) heard(words []phrases.Word, now time.Time) {
	if a.usesOwnMic() && a.game.link != linkConnected {
		return // a microphone test, or audio from just before Pureplay disconnected
	}
	if a.startsTalk(words) {
		a.stopRepeat()
		return
	}
	command, woke := a.book.AfterWake(words)
	if !woke {
		if now.After(a.followBy) {
			a.heardRepeat(words, now)
			return
		}
		command = words
	}
	a.followBy = time.Time{}
	a.stopRepeat()
	if said := phrases.TrimNoise(command); len(said) > 0 {
		a.answer(said, now)
		return
	}
	// "Hey, did you see that?" is not the start of a command.
	if woke && !a.paused && unknownTime(command) < longestNoise {
		a.followBy = now.Add(followUp)
	}
}

// answer does what was said after the wake word, or says why not.
func (a *App) answer(words []phrases.Word, now time.Time) {
	cmd, ok := a.book.Find(words)
	if !ok && phrases.IsTalk(words) {
		return
	}
	if a.paused && (!ok || cmd.Do != phrases.Wake) {
		return
	}
	said, sure := transcript(words), phrases.Sureness(words)
	log.Printf("heard %q (%.2f)", said, sure)
	switch {
	case !ok:
		a.fail(a.add(said, "", now), "That is not a command.")
	case sure < minConfidence:
		a.fail(a.add(said, cmd.Label, now), "That was not clear. Say it again.")
	default:
		e := a.run(cmd, said, now)
		a.stopRepeat()
		if cmd.Do.CanRepeat() && e.State != stateFailed {
			a.startRepeat(now)
		}
	}
}

func (a *App) expireFollowUp(now time.Time) bool {
	if a.followBy.IsZero() || !now.After(a.followBy) {
		return false
	}
	a.followBy = time.Time{}
	return true
}

// unknownTime is how many seconds of the words the recognizer could not place.
func unknownTime(words []phrases.Word) float64 {
	seconds := 0.0
	for _, w := range words {
		if w.Unknown() {
			seconds += w.End - w.Start
		}
	}
	return seconds
}

// startsTalk is whether the first wake word starts an ordinary sentence. A second "hey" in the
// middle of one is usually another word.
func (a *App) startsTalk(words []phrases.Word) bool {
	wake := strings.Fields(a.cfg.Wake)
	first := slices.IndexFunc(words, func(w phrases.Word) bool { return w.Text == wake[0] })
	return first >= 0 && phrases.IsTalk(words[min(len(words), first+len(wake)):])
}

func transcript(words []phrases.Word) string {
	said := make([]string, len(words))
	for i, w := range words {
		said[i] = w.Text
		if w.Unknown() {
			said[i] = "…"
		}
	}
	return strings.Join(said, " ")
}

func (a *App) sound(good bool) {
	if a.cfg.Sounds {
		a.opts.Tone(a.cfg.Speaker, good)
	}
}
