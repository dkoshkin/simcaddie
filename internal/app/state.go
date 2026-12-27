// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"slices"
	"time"

	"github.com/dkoshkin/simcaddie/internal/config"
	"github.com/dkoshkin/simcaddie/internal/keys"
	"github.com/dkoshkin/simcaddie/internal/pureplay"
	"github.com/dkoshkin/simcaddie/internal/update"
)

const (
	silentAfter = 2 * time.Second // of pure zeros, before saying that the microphone is silent
	micStarting = "Starting"      // the page looks for this text
	micWaiting  = "Waiting for Pureplay"
)

type status struct {
	OK   bool   `json:"ok"`
	Text string `json:"text"`
	Link string `json:"link,omitempty"` // for Pureplay, one of the link... constants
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
	History        []Entry      `json:"history"`
	Club           string       `json:"club"` // what Pureplay is on now
	Player         string       `json:"player"`
	Mic            status       `json:"mic"`
	MicWaiting     bool         `json:"micWaiting"` // closed until Pureplay connects, which is not a problem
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
	Install      installView     `json:"install"`
}

// state must be called with a.mu held.
func (a *App) state() *State {
	s := &State{
		Wake: a.cfg.Wake, Paused: a.paused, FollowUp: !a.followBy.IsZero(), History: []Entry{},
		Mic: a.micStatus(), MicWaiting: a.waitsForPureplay(), MicTest: !a.testUntil.IsZero(), MicCfg: a.cfg.Mic,
		Native: a.opts.Mic != nil, Level: a.level, Pureplay: a.linkStatus(),
		Speech: status{OK: a.known != nil && a.speechProblem == "", Text: a.speechProblem},
		Sounds: a.cfg.Sounds, Speaker: a.cfg.Speaker, SpeakerProblem: a.speakerProblem,
		Keys: []keyView{}, Clubs: []sayView{}, Carry: []carryView{}, Problem: a.saveProblem,
		Version: a.opts.Version, Newer: a.newer, CheckUpdates: a.cfg.CheckUpdates, Install: a.installView(),
	}
	if a.handler.addr != pureplay.DefaultAddr {
		s.PureplayCfg.Addr = pureplay.ShortAddress(a.handler.addr)
	}
	s.PureplayCfg.Fixed = a.opts.PureplayAddr != ""
	for _, e := range a.history {
		s.History = append(s.History, *e)
	}
	for _, k := range a.cfg.Keys {
		s.Keys = append(s.Keys, keyView{k.Phrases, k.Key, keys.Name(k.Key)})
	}
	for _, c := range a.cfg.Bags {
		if c.Type != "Putter" {
			s.Carry = append(s.Carry, carryView{c.ID, c.Type, c.Name, c.Owner, a.cfg.Carry[c.ID]})
		}
		say := a.book.SayFor(c, a.cfg.Bags)
		if view := (sayView{c.Name, say}); say != "" && !slices.Contains(s.Clubs, view) {
			s.Clubs = append(s.Clubs, view)
		}
	}
	if p := a.active(); p != nil {
		s.Player = p.Name
		if c := p.Club(); c != nil {
			s.Club = c.Name
		}
	}
	return s
}

// waitsForPureplay is whether the PC's own microphone is closed until Pureplay connects.
func (a *App) waitsForPureplay() bool { return a.usesOwnMic() && !a.micOn }

func (a *App) micStatus() status {
	switch {
	case a.waitsForPureplay():
		return status{Text: micWaiting}
	case a.micProblem != "":
		return status{Text: a.micProblem}
	case a.micSource != "" && a.micHeardAt.Sub(a.soundAt) > silentAfter:
		return status{Text: "On, but silent"}
	case a.micSource != "":
		return status{OK: true, Text: "Listening"}
	case a.cfg.Mic.Browser || a.opts.Mic == nil:
		return status{Text: "Off"}
	}
	return status{Text: micStarting}
}
