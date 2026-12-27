// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package pureplay

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

// The commands this app sends.
const (
	SetClub   = "club.set"
	ResetClub = "club.reset"
	NudgeAim  = "aim.nudge"
	ResetAim  = "aim.reset"
)

// Event is something that happened in the game: one of the types below.
type Event interface{ event() }

// Snapshot is the whole state of the game.
type Snapshot struct {
	Playing   bool // a round is being played
	Active    int  // playerId who is up, 0 when nobody is
	Players   []Player
	Readiness *Readiness // nil when Pureplay did not say
}

// Readiness is what can be sent now, and for whom.
type Readiness struct {
	ShotID          *string  `json:"shotId"`
	PlayerID        *int     `json:"playerId"`
	Controllable    bool     `json:"controllable"`
	AllowedCommands []string `json:"allowedCommands"`
	Blockers        []string `json:"blockers"`
}

// ShotStarted is a new shot being set up.
type ShotStarted struct {
	ShotID   string   `json:"shotId"`
	PlayerID int      `json:"playerId"`
	ClubID   *string  `json:"clubId"`
	Distance *float64 `json:"distanceToHoleM"`
}

// ShotLaunched is the ball being hit.
type ShotLaunched struct{}

// ClubChanged is a player moving to another club, by hand or otherwise.
type ClubChanged struct {
	PlayerID int     `json:"playerId"`
	ClubID   *string `json:"currentClubId"`
	Reason   string  `json:"reason"`
}

// ByHand is whether the player chose the club in Pureplay.
func (c *ClubChanged) ByHand() bool { return c.Reason == "user_selected" }

// BagChanged is a player's clubs changing.
type BagChanged struct {
	PlayerID int            `json:"playerId"`
	Bag      []phrases.Club `json:"bag"`
}

func (*Snapshot) event()     {}
func (*Readiness) event()    {}
func (*ShotStarted) event()  {}
func (*ShotLaunched) event() {}
func (*ClubChanged) event()  {}
func (*BagChanged) event()   {}

// Player is someone in the round. Bag is nil for players on another PC.
type Player struct {
	ID       int            `json:"playerId"`
	Name     string         `json:"name"`
	Distance *float64       `json:"distanceToHoleM"`
	Ball     []float64      `json:"ball"`
	Aim      []float64      `json:"aim"`
	ClubID   *string        `json:"clubId"`
	Bag      []phrases.Club `json:"bag"`
}

// Club is the one the player is on, or nil.
func (p *Player) Club() *phrases.Club {
	for i := range p.Bag {
		if p.ClubID != nil && p.Bag[i].ID == *p.ClubID {
			return &p.Bag[i]
		}
	}
	return nil
}

// Reply is Pureplay's answer to a command. The zero value means it never answered.
type Reply struct {
	OK   bool
	Data json.RawMessage
}

// request is anything this app sends.
type request struct {
	Type    string         `json:"type"`
	ID      string         `json:"id"`
	Command string         `json:"command,omitempty"`
	Data    map[string]any `json:"data,omitempty"`
}

// message is anything Pureplay sends.
type message struct {
	Type  string          `json:"type"`
	Event string          `json:"event"`
	ID    *string         `json:"id"`
	Seq   int             `json:"seq"`
	OK    bool            `json:"ok"`
	Data  json.RawMessage `json:"data"`
	Error *struct {
		Code         string `json:"code"`
		Message      string `json:"message"`
		RetryAfterMs int    `json:"retryAfterMs"`
	} `json:"error"`
}

const snapshotEvent = "state.snapshot"

// gameEvent is an event that this app asks Pureplay for.
type gameEvent struct {
	name string
	// decode is nil when asking for a new snapshot is the simplest way to catch up.
	decode func(data json.RawMessage) (Event, error)
}

// gameEvents has all of them. Pureplay sends no others, so this is the only place to add one.
var gameEvents = []gameEvent{
	{name: "context.invalidated"},
	{name: "match.started"},
	{name: "match.ended"},
	{name: "turn.changed"},
	{name: "player.joined"},
	{name: "player.left"},
	{name: "player.changed"},
	{name: "player.club_changed", decode: func(data json.RawMessage) (Event, error) {
		return decodeInto(&ClubChanged{}, data)
	}},
	{name: "player.bag_changed", decode: func(data json.RawMessage) (Event, error) {
		return decodeInto(&BagChanged{}, data)
	}},
	{name: "shot.initialized", decode: func(data json.RawMessage) (Event, error) {
		return decodeInto(&ShotStarted{}, data)
	}},
	{name: "shot.launched", decode: func(json.RawMessage) (Event, error) {
		return &ShotLaunched{}, nil // that it happened is all there is to know
	}},
	{name: "shot.ready_changed", decode: func(data json.RawMessage) (Event, error) {
		return decodeInto(&Readiness{}, data)
	}},
}

// subscriptions are the names of the events to ask for.
func subscriptions() []string {
	names := make([]string, len(gameEvents))
	for i, e := range gameEvents {
		names[i] = e.name
	}
	return names
}

func decodeInto(e Event, data json.RawMessage) (Event, error) {
	if err := json.Unmarshal(data, e); err != nil {
		return nil, err
	}
	return e, nil
}

// decodeEvent reads one event. It asks for a refresh when a new snapshot is the simplest way to
// catch up, and gives no event for that or for one this app does not use.
func decodeEvent(name string, data json.RawMessage) (e Event, refresh bool, err error) {
	decode := decodeSnapshot
	if name != snapshotEvent {
		i := slices.IndexFunc(gameEvents, func(e gameEvent) bool { return e.name == name })
		if i < 0 {
			return nil, false, nil
		}
		decode = gameEvents[i].decode
	}
	if decode == nil {
		return nil, true, nil
	}
	if e, err = decode(data); err != nil {
		return nil, false, fmt.Errorf("%s: %w", name, err)
	}
	return e, false, nil
}

func decodeSnapshot(data json.RawMessage) (Event, error) {
	var s struct {
		Session struct {
			Playing bool `json:"matchActive"`
		} `json:"session"`
		Turn *struct {
			Active *int `json:"activeShooterId"`
		} `json:"turn"`
		Players   []Player   `json:"players"`
		Readiness *Readiness `json:"readiness"`
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	out := &Snapshot{Playing: s.Session.Playing, Players: s.Players, Readiness: s.Readiness}
	if s.Turn != nil && s.Turn.Active != nil {
		out.Active = *s.Turn.Active
	}
	return out, nil
}
