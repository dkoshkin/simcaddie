// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/dkoshkin/simcaddie/internal/phrases"
	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

const (
	wantFor  = time.Minute // to wait for the next shot before forgetting a club
	maxTries = 4           // club.set commands for one request
)

// want is a club that was asked for. It is kept until that shot is hit.
type want struct {
	cmd       phrases.Command
	entry     *Entry
	until     time.Time
	tries     int
	isSending bool
	isDone    bool // Pureplay is on it, though it can still move off it before the shot
}

// wantClub asks for a club now, or as soon as the next shot is ready.
func (a *App) wantClub(cmd phrases.Command, e *Entry, now time.Time) {
	a.dropWant("Replaced by your next command.")
	if problem := a.linkProblem(); problem != "" {
		a.fail(e, problem)
		return
	}
	e.Result = "Waiting for your shot to be ready."
	a.want = &want{cmd: cmd, entry: e, until: now.Add(wantFor)}
	a.apply()
}

// dropWant forgets the club that was asked for, and says why if it was still waiting.
func (a *App) dropWant(why string) {
	if a.want != nil && !a.want.isDone {
		a.want.entry.fail(why)
	}
	a.want = nil
}

func (a *App) expireWant(now time.Time) bool {
	if a.want == nil || a.want.isDone || !now.After(a.want.until) {
		return false
	}
	a.dropWant("No shot was ready within a minute, so this was dropped.")
	return true
}

// apply asks Pureplay for the club we want, if it is ready and not already on it.
func (a *App) apply() {
	w, p := a.want, a.active()
	if w == nil || w.isSending || p == nil || !a.isAllowed(pureplay.SetClub) {
		return
	}
	club, ok := w.cmd.Resolve(p.Bag)
	isOnClub := p.ClubID != nil && *p.ClubID == club.ID
	switch {
	case !ok:
		a.fail(w.entry, fmt.Sprintf("There is no %s in %s’s bag.", w.cmd.Label, p.Name))
		a.want = nil
	case isOnClub:
		if !w.isDone {
			w.isDone = true
			w.entry.Label = club.Name
			w.entry.succeed("Pureplay is on your " + club.Name + ".")
		}
	case w.tries >= maxTries:
		if !w.isDone {
			a.fail(w.entry, "Pureplay did not accept this club.")
		}
		a.want = nil
	default:
		a.sendClub(w, club)
	}
}

func (a *App) sendClub(w *want, club phrases.Club) {
	w.isSending = true
	w.tries++
	log.Printf("pureplay: selecting %s", club.Name)
	a.send(pureplay.SetClub, map[string]any{"clubId": club.ID}, func(reply *pureplay.Reply) {
		w.isSending = false
		var r struct {
			PlayerID int     `json:"playerId"`
			ClubID   *string `json:"clubId"`
		}
		if reply == nil || !reply.OK || json.Unmarshal(reply.Data, &r) != nil {
			return // the next readiness change tries again
		}
		if p := a.player(r.PlayerID); p != nil {
			p.ClubID = r.ClubID
		}
		a.apply()
	})
}
