// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"encoding/json"
	"log"
	"slices"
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
	cmd     phrases.Command
	entry   *Entry
	until   time.Time
	tries   int
	sending bool
	done    bool
}

// wantClub asks for a club now, or as soon as the next shot is ready. When it fails, it has played the
// sound for that.
func (a *App) wantClub(cmd phrases.Command, e *Entry, now time.Time) {
	a.dropWant("Replaced by your next command.")
	if problem := a.linkProblem(); problem != "" {
		e.finish(false, "%s", problem)
		a.sound(false)
		return
	}
	e.Result = "Waiting for your shot to be ready."
	a.want = &want{cmd: cmd, entry: e, until: now.Add(wantFor)}
	a.apply()
}

// dropWant forgets the club that was asked for, and says why if it was still waiting.
func (a *App) dropWant(why string) {
	if a.want != nil && !a.want.done {
		a.want.entry.finish(false, "%s", why)
	}
	a.want = nil
}

// apply asks Pureplay for the club we want, if it is ready and not already on it.
func (a *App) apply() {
	w, p := a.want, a.active()
	if w == nil || w.sending || p == nil || !slices.Contains(a.game.allowed, pureplay.SetClub) {
		return
	}
	club, ok := w.cmd.Resolve(p.Bag)
	if !ok {
		w.entry.finish(false, "There is no %s in %s's bag.", w.cmd.Label, p.Name)
		a.want = nil
		a.sound(false)
		return
	}
	if p.ClubID != nil && *p.ClubID == club.ID {
		if !w.done {
			w.done = true
			w.entry.Label = club.Name
			w.entry.finish(true, "Pureplay is on your %s.", club.Name)
		}
		return
	}
	if w.tries >= maxTries {
		if !w.done {
			w.entry.finish(false, "Pureplay did not accept this club.")
			a.sound(false)
		}
		a.want = nil
		return
	}
	w.sending = true
	w.tries++
	log.Printf("pureplay: selecting %s", club.Name)
	a.send(pureplay.SetClub, map[string]any{"clubId": club.ID}, func(reply *pureplay.Reply) {
		w.sending = false
		var r struct {
			PlayerID int     `json:"playerId"`
			ClubID   *string `json:"clubId"`
		}
		if reply != nil && reply.OK && json.Unmarshal(reply.Data, &r) == nil {
			if p := a.player(r.PlayerID); p != nil {
				p.ClubID = r.ClubID
			}
			a.apply()
		}
		// If not, the next readiness change tries again.
	})
}
