// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"log"
	"time"

	"github.com/dkoshkin/simcaddie/internal/phrases"
	"github.com/dkoshkin/simcaddie/internal/speech"
)

// runSpeech listens for as long as the app runs.
func (a *App) runSpeech(ctx context.Context) {
	model, err := speech.Start(a.opts.CacheDir)
	if err != nil {
		log.Printf("speech: %v", err)
		a.update(func() { a.speechProblem = "Speech recognition could not start: " + err.Error() })
		return
	}
	log.Print("speech: ready")
	a.update(func() {
		a.known = model.Knows
		a.rebuild()
	})
	if a.opts.Installer != nil {
		a.opts.Installer.DeleteBackup() // this version works
	}
	var rec *speech.Recognizer // for the current phrases and audio, or nil
	stop := func() {
		if rec != nil {
			rec.Close()
			rec = nil
		}
	}
	defer stop()
	var from audioChunk
	for {
		var chunk audioChunk
		select {
		case <-ctx.Done():
			return
		case <-a.newBook:
			stop()
			continue
		case chunk = <-a.audioIn:
		}
		if chunk.source != from.source || chunk.rate != from.rate {
			stop()
		}
		if rec == nil {
			a.mu.Lock()
			grammar := a.book.Grammar
			a.mu.Unlock()
			if rec, err = model.NewRecognizer(chunk.rate, grammar); err != nil {
				log.Printf("speech: %v", err)
				a.update(func() { a.speechProblem = phrases.Sentence(err.Error()) })
				return
			}
			from = chunk
		}
		if words := rec.Push(chunk.samples); len(words) > 0 {
			//nolint:contextcheck // A key press goes on by itself, with its own time limit.
			a.update(func() { a.heard(words, time.Now()) })
		}
	}
}
