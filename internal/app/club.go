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

const replaced = "Replaced by your next command."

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
	a.replaceWant(replaced)
	if problem := a.linkProblem(); problem != "" {
		a.fail(e, problem)
		return
	}
	e.Result = "Waiting for your shot to be ready."
	a.want = &want{cmd: cmd, entry: e, until: now.Add(wantFor)}
	a.apply()
}

// stepClub asks for the club some steps from the one the player is on, along a bag that goes from the longest
// club to the shortest. It works out which one that is only once, so that trying again never goes further.
func (a *App) stepClub(by int, e *Entry, now time.Time) {
	if problem := a.linkProblem(); problem != "" {
		a.fail(e, problem)
		return
	}
	p := a.active()
	if p == nil || !a.isAllowed(pureplay.SetClub) {
		a.fail(e, notNow) // the club to start from is only known once the shot is ready
		return
	}
	from := a.clubToBe(p)
	if from == nil {
		a.fail(e, "Pureplay did not say which club you are on.")
		return
	}
	to, ok := phrases.Step(p.Bag, from.ID, by)
	switch {
	case from.IsPutter():
		a.fail(e, "More club and less club do not work from the putter.")
	case !ok && by < 0:
		a.fail(e, "You are on your longest club.")
	case !ok:
		a.fail(e, "You are on your shortest club.")
	default:
		a.wantClub(phrases.Command{Do: phrases.SelectID, Arg: to.ID, Label: to.Name}, e, now)
	}
}

// clubToBe is the club that was asked for, which Pureplay may not be on yet, or else the one the player is on.
// It is nil when that is not known.
func (a *App) clubToBe(p *pureplay.Player) *phrases.Club {
	if a.want != nil {
		if club, ok := a.want.cmd.Resolve(p.Bag); ok {
			return &club
		}
	}
	return p.Club()
}

// dropWant gives up on the club that was asked for. If it was still waiting, the player hears that.
func (a *App) dropWant(why string) {
	if a.want != nil && !a.want.isDone {
		a.fail(a.want.entry, why)
	}
	a.want = nil
}

// replaceWant is for when the player asked for something else. That needs no sound for the club before it.
func (a *App) replaceWant(why string) {
	if a.want != nil && !a.want.isDone {
		a.want.entry.State, a.want.entry.Result = stateFailed, why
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
			a.succeed(w.entry, "Pureplay is on your "+club.Name+".")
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
