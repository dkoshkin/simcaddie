// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"errors"
	"log"
	"strings"
	"time"

	"github.com/dkoshkin/simcaddie/internal/keys"
	"github.com/dkoshkin/simcaddie/internal/phrases"
	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

const historyLength = 8

// entryState is how a command is going.
type entryState string

const (
	stateWaiting entryState = "waiting"
	stateDone    entryState = "done"
	stateFailed  entryState = "failed"
)

// Entry is one command and how it went.
type Entry struct {
	Said   string     `json:"said"`
	Label  string     `json:"label"`
	Result string     `json:"result"`
	State  entryState `json:"state"`
	At     int64      `json:"at"`
}

// succeed ends a command that is done, and lets the player hear that. A command that Pureplay carries out
// is only done once Pureplay says so.
func (a *App) succeed(e *Entry, result string) {
	e.State, e.Result = stateDone, result
	a.sound(true)
}

// fail ends a command that did not work, and lets the player hear that.
func (a *App) fail(e *Entry, why string) {
	e.State, e.Result = stateFailed, why
	a.sound(false)
}

func (a *App) add(said, label string, now time.Time) *Entry {
	e := &Entry{Said: said, Label: label, State: stateWaiting, At: now.UnixMilli()}
	a.history = append([]*Entry{e}, a.history[:min(len(a.history), historyLength-1)]...)
	return e
}

// run carries out a command, and returns how it is going. The caller holds a.mu.
func (a *App) run(cmd phrases.Command, said string, now time.Time) *Entry {
	e := a.add(said, cmd.Label, now)
	switch cmd.Do {
	case phrases.Sleep:
		a.paused = true
		a.succeed(e, "Say “"+a.cfg.Wake+", wake up” to resume.")
	case phrases.Wake:
		a.paused = false
		a.succeed(e, "Ready.")
	case phrases.PressKey:
		a.press(cmd.Arg, e)
	case phrases.NudgeAim:
		a.nudgeAim(cmd, e)
	case phrases.ResetAim:
		a.command(pureplay.ResetAim, nil, e, func(pureplay.Reply) string { return "Back to Pureplay’s aim." })
	case phrases.LongerClub:
		a.stepClub(-1, e, now)
	case phrases.ShorterClub:
		a.stepClub(1, e, now)
	case phrases.SuggestClub:
		a.replaceWant(replaced)
		a.command(pureplay.ResetClub, nil, e, func(pureplay.Reply) string { return "Using Pureplay’s suggestion." })
	default:
		a.wantClub(cmd, e, now)
	}
	return e
}

// press sends a key without holding the lock, because it can take a while.
func (a *App) press(key string, e *Entry) {
	name, addr := keys.Name(key), a.addr
	e.Result = "Pressing " + name + "."
	go func() {
		err := errors.New("keys only work when simcaddie runs on the same computer as Pureplay")
		if onThisComputer(addr) {
			err = a.opts.Press(key)
		}
		a.update(func() {
			if err != nil {
				log.Printf("key %s: %v", key, err)
				a.fail(e, sentence(err.Error()))
				return
			}
			a.succeed(e, "Pressed "+name+".")
		})
	}()
}

// sentence makes a full sentence for the player, such as from an error.
func sentence(text string) string { return strings.TrimSuffix(phrases.Sentence(text), ".") + "." }
