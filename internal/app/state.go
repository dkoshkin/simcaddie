// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"slices"

	"github.com/dkoshkin/simcaddie/internal/config"
	"github.com/dkoshkin/simcaddie/internal/keys"
	"github.com/dkoshkin/simcaddie/internal/pureplay"
	"github.com/dkoshkin/simcaddie/internal/update"
)

type status struct {
	OK   bool      `json:"ok"`
	Text string    `json:"text"`
	Link linkState `json:"link,omitempty"` // only for Pureplay
}

type pureplayView struct {
	Addr  string `json:"addr"`  // "" for this computer
	Fixed bool   `json:"fixed"` // set when the app was started, so it cannot be changed
}

type keyView struct {
	Phrases []string `json:"phrases"`
	Key     string   `json:"key"`
	Name    string   `json:"name"`
}

type sayView struct {
	Name string `json:"name"`
	Say  string `json:"say"`
}

type carryView struct {
	ID    string `json:"id"`
	Type  string `json:"type"` // the page groups by it
	Name  string `json:"name"`
	Owner string `json:"owner"`
	Yards int    `json:"yards"`
}

// State is everything the page shows.
type State struct {
	Wake           string       `json:"wake"`
	Paused         bool         `json:"paused"`
	FollowUp       bool         `json:"followUp"` // heard the wake word, waiting for the rest
	Repeat         bool         `json:"repeat"`   // some commands need no wake word now
	History        []Entry      `json:"history"`
	Club           string       `json:"club"` // what Pureplay is on now
	Player         string       `json:"player"`
	Mic            micView      `json:"mic"`
	MicTest        bool         `json:"micTest"`
	MicCfg         config.Mic   `json:"micChoice"`
	Native         bool         `json:"nativeMic"`
	Level          int          `json:"level"`
	Pureplay       status       `json:"pureplay"`
	Speech         status       `json:"speech"`
	PureplayCfg    pureplayView `json:"pureplayChoice"`
	Sounds         bool         `json:"sounds"`
	Speaker        string       `json:"speaker"` // "" for the default output device
	SpeakerProblem string       `json:"speakerProblem"`
	Keys           []keyView    `json:"keys"`
	Clubs          []sayView    `json:"clubs"` // the bag, and what to say for each
	Carry          []carryView  `json:"carry"`
	Problem        string       `json:"problem"`

	Version      string          `json:"version"`
	Newer        *update.Release `json:"newer"` // null when there is none
	CheckUpdates bool            `json:"checkUpdates"`
	AutoUpdate   bool            `json:"autoUpdate"`
	Install      installView     `json:"install"`
}

// state must be called with a.mu held.
func (a *App) state() *State {
	s := &State{
		Wake:           a.cfg.Wake,
		Paused:         a.paused,
		FollowUp:       !a.followBy.IsZero(),
		Repeat:         a.isRepeating(),
		History:        make([]Entry, len(a.history)),
		Mic:            a.micView(),
		MicTest:        a.mic.isTested(),
		MicCfg:         a.cfg.Mic,
		Native:         a.opts.Mic != nil,
		Level:          a.mic.level,
		Pureplay:       a.linkStatus(),
		Speech:         status{OK: a.known != nil && a.speechProblem == "", Text: a.speechProblem},
		PureplayCfg:    a.pureplayView(),
		Sounds:         a.cfg.Sounds,
		Speaker:        a.cfg.Speaker,
		SpeakerProblem: a.speakerProblem,
		Keys:           a.keyViews(),
		Clubs:          a.says,
		Carry:          a.carryViews(),
		Problem:        a.saveProblem,
		Version:        a.opts.Version,
		Newer:          a.newer,
		CheckUpdates:   a.cfg.CheckUpdates,
		AutoUpdate:     a.cfg.AutoUpdate,
		Install:        a.installView(),
	}
	for i, e := range a.history {
		s.History[i] = *e
	}
	if p := a.active(); p != nil {
		s.Player = p.Name
		if c := p.Club(); c != nil {
			s.Club = c.Name
		}
	}
	return s
}

func (a *App) pureplayView() pureplayView {
	view := pureplayView{Fixed: a.opts.PureplayAddr != ""}
	if a.addr != pureplay.DefaultAddr {
		view.Addr = pureplay.ShortAddress(a.addr)
	}
	return view
}

func (a *App) keyViews() []keyView {
	views := make([]keyView, len(a.cfg.Keys))
	for i, k := range a.cfg.Keys {
		views[i] = keyView{Phrases: k.Phrases, Key: k.Key, Name: keys.Name(k.Key)}
	}
	return views
}

// sayViews leaves out a club that nothing selects, and one that looks the same as another player's.
func (a *App) sayViews() []sayView {
	views := []sayView{}
	for _, c := range a.cfg.Bags {
		view := sayView{Name: c.Name, Say: a.book.SayFor(c, a.cfg.Bags)}
		if view.Say != "" && !slices.Contains(views, view) {
			views = append(views, view)
		}
	}
	return views
}

func (a *App) carryViews() []carryView {
	views := []carryView{}
	for _, c := range a.cfg.Bags {
		if !c.IsPutter() {
			views = append(views, carryView{
				ID:    c.ID,
				Type:  c.Type,
				Name:  c.Name,
				Owner: c.Owner,
				Yards: a.cfg.Carry[c.ID],
			})
		}
	}
	return views
}
