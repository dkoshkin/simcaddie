// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/dkoshkin/simcaddie/internal/keys"
	"github.com/dkoshkin/simcaddie/internal/phrases"
	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

const historyLength = 8

// How a command is going.
const (
	stateWaiting = "waiting"
	stateDone    = "done"
	stateFailed  = "failed"
)

// Entry is one command and how it went.
type Entry struct {
	Said   string `json:"said"`
	Label  string `json:"label"`
	Result string `json:"result"`
	State  string `json:"state"` // waiting, done, failed
	At     int64  `json:"at"`
}

func (e *Entry) finish(ok bool, format string, args ...any) {
	e.State, e.Result = stateDone, fmt.Sprintf(format, args...)
	if !ok {
		e.State = stateFailed
	}
}

func (a *App) add(said, label string, now time.Time) *Entry {
	e := &Entry{Said: said, Label: label, State: stateWaiting, At: now.UnixMilli()}
	a.history = append([]*Entry{e}, a.history[:min(len(a.history), historyLength-1)]...)
	return e
}

// run carries out a command. The caller holds a.mu.
func (a *App) run(cmd phrases.Command, said string, now time.Time) {
	e := a.add(said, cmd.Label, now)
	switch cmd.Do {
	case phrases.Sleep:
		a.paused = true
		e.finish(true, "Say “%s, wake up” to resume.", a.cfg.Wake)
	case phrases.Wake:
		a.paused = false
		e.finish(true, "Ready.")
	case phrases.PressKey:
		a.press(cmd.Arg, e)
		return // the sound comes after the key press
	case phrases.NudgeAim:
		a.nudgeAim(cmd, e)
	case phrases.ResetAim:
		a.command(pureplay.ResetAim, nil, e, func(pureplay.Reply) string {
			return "Back to Pureplay’s aim."
		})
	case phrases.SuggestClub:
		a.dropWant("Replaced by your next command.")
		a.command(pureplay.ResetClub, nil, e, func(pureplay.Reply) string { return "Using Pureplay’s suggestion." })
	default:
		a.wantClub(cmd, e, now)
		if e.State == stateFailed {
			return
		}
	}
	a.sound(e.State != stateFailed)
}

// press sends a key without holding the lock, because it can take a while.
func (a *App) press(key string, e *Entry) {
	e.Result = "Pressing " + keys.Name(key) + "."
	addr := a.handler.addr
	go func() {
		err := errors.New("keys only work when simcaddie runs on the same computer as Pureplay")
		if onThisComputer(addr) {
			err = a.opts.Press(key)
		}
		a.update(func() {
			if err != nil {
				log.Printf("key %s: %v", key, err)
				e.finish(false, "%s.", strings.TrimSuffix(phrases.Sentence(err.Error()), "."))
				a.sound(false)
				return
			}
			e.finish(true, "Pressed %s.", keys.Name(key))
			a.sound(true)
		})
	}()
}
