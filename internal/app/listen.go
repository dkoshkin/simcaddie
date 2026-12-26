// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"fmt"
	"log"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

const (
	recordSeconds = 15
	minConfidence = 0.6             // the least sure word of a command
	followUp      = 5 * time.Second // to finish after saying only the wake word
	silence       = -120.0          // dB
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
	pcm := make([]int16, len(samples))
	sum := 0.0
	for i, v := range samples {
		pcm[i] = int16(max(-1, min(1, v)) * 32767)
		sum += float64(v) * float64(v)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if source == ownMic && !a.micOn {
		return nil // the last bit before it closed
	}
	if a.micSource != source || a.rate != rate {
		a.micSource, a.rate, a.audio, a.soundAt = source, rate, nil, now
		a.changed()
	}
	a.micHeardAt = now
	if a.micProblem != "" {
		a.micProblem = ""
		a.changed()
	}
	db := silence
	if sum > 0 {
		db, a.soundAt = max(silence, 10*math.Log10(sum/float64(len(samples)))), now
	}
	if level := int(max(0, min(10, (db+60)/5))); level != a.level {
		a.level = level
		a.changed()
	}
	a.audio = append(a.audio, pcm...)
	if drop := len(a.audio) - recordSeconds*rate; drop > 0 {
		a.audio = slices.Delete(a.audio, 0, drop)
	}
	if a.known == nil {
		return nil // the speech engine is still starting
	}
	select {
	case a.audioIn <- audioChunk{source, rate, pcm}:
	default:
		log.Print("speech: this PC is too busy to keep up, so some audio was skipped")
	}
	return nil
}

// heard takes one recognized sentence. The caller holds a.mu.
func (a *App) heard(words []phrases.Word, now time.Time) {
	if a.usesOwnMic() && a.game.link != linkConnected {
		return // a microphone test, or audio from just before Pureplay disconnected
	}
	if a.startsTalk(words) {
		return
	}
	rest, woke := a.book.AfterWake(words)
	if !woke {
		if now.After(a.followBy) {
			return // room talk: not kept or logged
		}
		rest = words
	}
	a.followBy = time.Time{}
	talk := 0.0 // seconds of other words
	for _, w := range rest {
		if w.Unknown() {
			talk += w.End - w.Start
		}
	}
	rest = phrases.TrimNoise(rest)
	if len(rest) == 0 {
		// "Hey, did you see that?" is not the start of a command.
		if woke && !a.paused && talk < 0.6 {
			a.followBy = now.Add(followUp)
		}
		return
	}
	cmd, ok := a.book.Find(rest)
	if !ok && phrases.IsTalk(rest) {
		return
	}
	if a.paused && (!ok || cmd.Do != phrases.Wake) {
		return
	}
	said, sure := transcript(rest), phrases.Sureness(rest)
	log.Printf("heard %q (%.2f)", said, sure)
	switch {
	case !ok:
		a.add(said, "", now).finish(false, "That is not a command I know.")
	case sure < minConfidence:
		a.add(said, cmd.Label, now).finish(false, "I was not sure enough. Say it again.")
	default:
		a.run(cmd, said, now)
		return
	}
	a.sound(false)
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
		a.opts.Tone(good)
	}
}
