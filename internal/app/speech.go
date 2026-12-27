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
	model, err := a.startSpeech()
	if err != nil {
		log.Printf("speech: %v", err)
		a.update(func() { a.speechProblem = "Speech recognition could not start: " + err.Error() })
		return
	}
	l := &listener{model: model, grammar: a.grammar}
	defer l.startOver()
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.newBook:
			l.startOver()
		case chunk := <-a.audioIn:
			words, err := l.listen(chunk)
			if err != nil {
				log.Printf("speech: %v", err)
				a.update(func() { a.speechProblem = phrases.Sentence(err.Error()) })
				return
			}
			if len(words) > 0 {
				//nolint:contextcheck // A key press goes on by itself, with its own time limit.
				a.update(func() { a.heard(words, time.Now()) })
			}
		}
	}
}

// startSpeech loads the model, and with it the words that phrases can have.
func (a *App) startSpeech() (*speech.Model, error) {
	model, err := speech.Start(a.opts.CacheDir)
	if err != nil {
		return nil, err
	}
	log.Print("speech: ready")
	a.update(func() {
		a.known = model.Knows
		a.rebuild()
	})
	if a.opts.Installer != nil {
		a.opts.Installer.DeleteBackup() // this version works
	}
	return model, nil
}

func (a *App) grammar() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.book.Grammar
}

// listener finds the sentences in the audio. A recognizer only works for one grammar and one kind of
// audio, so it makes a new one when either changes.
type listener struct {
	model   *speech.Model
	grammar func() string // the one to use now

	recognizer *speech.Recognizer // nil until there is audio for it
	source     string             // of the audio it is for
	rate       int
}

// listen returns the words of a sentence once it has ended.
func (l *listener) listen(chunk audioChunk) ([]phrases.Word, error) {
	if chunk.source != l.source || chunk.rate != l.rate {
		l.startOver()
	}
	if l.recognizer == nil {
		recognizer, err := l.model.NewRecognizer(chunk.rate, l.grammar())
		if err != nil {
			return nil, err
		}
		l.recognizer, l.source, l.rate = recognizer, chunk.source, chunk.rate
	}
	return l.recognizer.Push(chunk.samples), nil
}

// startOver forgets a sentence that has not ended.
func (l *listener) startOver() {
	if l.recognizer != nil {
		l.recognizer.Close()
		l.recognizer = nil
	}
}
