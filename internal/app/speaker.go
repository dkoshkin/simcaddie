// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"log"
	"net/http"
	"slices"
	"time"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

const speakerCheck = 3 * time.Second // how often to look for the chosen output device

type speakersView struct {
	Supported bool     `json:"supported"`
	Names     []string `json:"names"`
}

func (a *App) setSpeaker(x *action) error {
	a.cfg.Speaker, a.speakerProblem = x.Name, ""
	a.save()
	poke(a.speakerChanged)
	return nil
}

// findSpeaker says what is wrong with an output device, or "". It can be slow, so call it without
// holding the lock.
func (a *App) findSpeaker(name string) string {
	if name == "" || slices.Contains(a.opts.Speakers(), name) {
		return ""
	}
	return name + " is unplugged"
}

// watchSpeaker keeps track of whether the chosen output device is there.
func (a *App) watchSpeaker(ctx context.Context) {
	if a.opts.Speakers == nil {
		return
	}
	check := time.NewTicker(speakerCheck)
	defer check.Stop()
	for ctx.Err() == nil {
		name := a.speaker()
		problem := a.findSpeaker(name)
		a.mu.Lock()
		if a.cfg.Speaker == name && a.speakerProblem != problem { // or another one was chosen meanwhile
			if problem != "" {
				log.Printf("sound: %s", problem)
			}
			a.speakerProblem = problem
			a.changed()
		}
		a.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-a.speakerChanged:
		case <-check.C:
		}
	}
}

func (a *App) speaker() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.Speaker
}

func (a *App) getSpeakers(w http.ResponseWriter, _ *http.Request) {
	view := speakersView{Names: []string{}}
	if a.opts.Speakers != nil {
		view.Supported = true
		view.Names = append(view.Names, a.opts.Speakers()...)
	}
	writeJSON(w, view)
}

// postTestSpeaker plays a sound even when sounds are off, because the player asks for it.
func (a *App) postTestSpeaker(w http.ResponseWriter, _ *http.Request) {
	if a.opts.Speakers == nil {
		http.Error(w, "Not on this computer.", http.StatusNotFound)
		return
	}
	name := a.speaker()
	if problem := a.findSpeaker(name); problem != "" {
		http.Error(w, phrases.Sentence(problem)+".", http.StatusUnprocessableEntity)
		return
	}
	a.opts.Tone(name, true)
	w.WriteHeader(http.StatusNoContent)
}
