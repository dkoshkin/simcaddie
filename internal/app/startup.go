// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

// Startup is whether the app starts with the PC. It can be slow, so call it without holding the lock.
type Startup interface {
	On() (bool, error)
	Set(on bool) error
	// Refresh makes the PC start this copy of the app, if it already starts one.
	Refresh() error
}

type startupView struct {
	Supported bool   `json:"supported"`
	On        bool   `json:"on"`
	Problem   string `json:"problem"`
}

func (a *App) refreshStartup() {
	if a.opts.Startup == nil {
		return
	}
	if err := a.opts.Startup.Refresh(); err != nil {
		log.Printf("start with the PC: %v", err)
	}
}

// getStartup asks each time, because the player can also change it outside this app.
func (a *App) getStartup(w http.ResponseWriter, _ *http.Request) {
	var view startupView
	if a.opts.Startup != nil {
		on, err := a.opts.Startup.On()
		view = startupView{Supported: true, On: on}
		if err != nil {
			view.Problem = phrases.Sentence(err.Error()) + "."
		}
	}
	writeJSON(w, view)
}

func (a *App) postStartup(w http.ResponseWriter, r *http.Request) {
	if a.opts.Startup == nil {
		http.Error(w, "Not on this computer.", http.StatusNotFound)
		return
	}
	var x struct {
		On bool `json:"on"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&x); err != nil {
		http.Error(w, "bad request: "+err.Error(), http.StatusBadRequest)
		return
	}
	if err := a.opts.Startup.Set(x.On); err != nil {
		log.Printf("start with the PC: %v", err)
		http.Error(w, phrases.Sentence(err.Error())+".", http.StatusUnprocessableEntity)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
