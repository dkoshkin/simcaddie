// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

const replyWithin = 5 * time.Second // before giving up on an answer

const notNow = "Pureplay cannot do that right now."

// pendingReply is a command that Pureplay has not answered yet.
type pendingReply struct {
	done  func(*pureplay.Reply) // gets nil when there will be no answer
	until time.Time
}

// command sends one command for the player who is up and reports how it went. When it worked, done gives
// the text for the player.
func (a *App) command(name string, data map[string]any, e *Entry, done func(pureplay.Reply) string) {
	if problem := a.linkProblem(); problem != "" {
		a.fail(e, problem)
		return
	}
	if a.active() == nil || !a.isAllowed(name) {
		a.fail(e, notNow)
		return
	}
	a.send(name, data, func(r *pureplay.Reply) {
		switch {
		case r == nil:
			a.fail(e, "Pureplay did not answer.")
		case !r.OK:
			a.fail(e, "Pureplay did not accept it.")
		default:
			a.succeed(e, done(*r))
		}
	})
}

// isAllowed is whether Pureplay accepts a command right now.
func (a *App) isAllowed(name string) bool { return slices.Contains(a.game.allowed, name) }

// send gives done the answer, or nil when none comes.
func (a *App) send(name string, data map[string]any, done func(*pureplay.Reply)) {
	if data == nil {
		data = map[string]any{}
	}
	data["playerId"] = a.game.active
	a.commandNo++
	id := fmt.Sprint("c-", a.commandNo)
	a.pending[id] = pendingReply{done: done, until: time.Now().Add(replyWithin)}
	a.client.Send(id, name, data)
}

// reply gives a command its answer, or nil if there is none. An answer that comes too late is ignored.
func (a *App) reply(id string, r *pureplay.Reply) {
	if p, ok := a.pending[id]; ok {
		delete(a.pending, id)
		p.done(r)
	}
}

func (a *App) expireReplies(now time.Time) bool {
	hasExpired := false
	for id, p := range a.pending {
		if now.After(p.until) {
			log.Printf("pureplay: no answer to command %s", id)
			a.reply(id, nil)
			hasExpired = true
		}
	}
	return hasExpired
}
