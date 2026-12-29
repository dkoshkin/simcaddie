// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"slices"

	"github.com/dkoshkin/simcaddie/internal/phrases"
	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

// game is what Pureplay last told us.
type game struct {
	link      linkState
	isClosed  bool // nothing answered the last attempt to connect, so Pureplay is not running
	lostRound bool // the connection to another computer was lost during a round, which may still go on
	control   bool // the player allowed "Aim and club"
	isPlaying bool // a round is being played
	players   []pureplay.Player
	active    int // playerId who is up, 0 when nobody is
	shot      string
	allowed   []string // commands Pureplay accepts right now
	blockers  []string
}

// onEvent applies one event. The caller holds a.mu.
func (a *App) onEvent(e pureplay.Event) {
	switch e := e.(type) {
	case *pureplay.Snapshot:
		a.game.isPlaying, a.game.players, a.game.active = e.Playing, e.Players, e.Active
		a.learnClubs()
		a.setReadiness(e.Readiness)
	case *pureplay.Readiness:
		a.setReadiness(e)
	case *pureplay.ShotStarted:
		a.game.active = e.PlayerID
		if p := a.player(e.PlayerID); p != nil {
			p.ClubID, p.Distance = e.ClubID, e.Distance
			p.Ball, p.Aim = nil, nil // from the shot before
		}
		a.startShot(e.ShotID)
	case *pureplay.ShotLaunched:
		a.stopRepeat()
		// A club asked for from here on is for the next shot. When someone on another PC hits,
		// a club that is waiting is still for this PC's next shot.
		if a.active() != nil {
			a.dropWant("The shot was hit first.")
		}
	case *pureplay.ClubChanged:
		if p := a.player(e.PlayerID); p != nil {
			p.ClubID = e.ClubID
		}
		if e.PlayerID == a.game.active && e.ByHand() {
			a.replaceWant("You chose a club in Pureplay instead.")
		}
		a.apply()
	case *pureplay.BagChanged:
		if p := a.player(e.PlayerID); p != nil {
			p.Bag = e.Bag
		}
		a.learnClubs()
		a.apply()
	}
}

func (a *App) setReadiness(r *pureplay.Readiness) {
	a.game.allowed, a.game.blockers = nil, nil
	if r == nil {
		return
	}
	a.game.blockers = r.Blockers
	if r.Controllable {
		a.game.allowed = r.AllowedCommands
	}
	if r.PlayerID != nil {
		a.game.active = *r.PlayerID
	}
	if r.ShotID != nil {
		a.startShot(*r.ShotID)
	}
	a.apply()
}

func (a *App) startShot(id string) {
	if id != a.game.shot {
		a.game.shot = id
		if a.want != nil && a.want.isDone {
			a.want = nil // it was for the shot before
		}
	}
}

func (a *App) player(id int) *pureplay.Player {
	for i := range a.game.players {
		if a.game.players[i].ID == id {
			return &a.game.players[i]
		}
	}
	return nil
}

// active is the player who is up, if they are on this PC.
func (a *App) active() *pureplay.Player {
	if p := a.player(a.game.active); p != nil && p.Bag != nil {
		return p
	}
	return nil
}

// learnClubs keeps the club names of everyone on this PC, so they can be said.
func (a *App) learnClubs() {
	var clubs []phrases.Club
	for _, p := range a.game.players {
		for _, c := range p.Bag {
			c.Owner = p.Name
			clubs = append(clubs, c)
		}
	}
	if len(clubs) > 0 && !slices.Equal(clubs, a.cfg.Bags) {
		a.cfg.Bags = clubs
		a.save()
		a.rebuild()
	}
}
