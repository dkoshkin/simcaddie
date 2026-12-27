// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/dkoshkin/simcaddie/internal/config"
	"github.com/dkoshkin/simcaddie/internal/keys"
	"github.com/dkoshkin/simcaddie/internal/phrases"
)

const (
	maxCarry       = 400 // yards
	maxPhraseWords = 6
)

// action is something done on the page. Each one uses only some of the fields.
type action struct {
	Do      string   `json:"do"`
	On      bool     `json:"on"`
	Name    string   `json:"name"`
	Phrases []string `json:"phrases"`
	Key     string   `json:"key"`
	Index   int      `json:"index"`
	Yards   int      `json:"yards"`
}

// actions run with a.mu held.
var actions = map[string]func(*App, *action) error{
	"pause":        (*App).setPaused,
	"run":          (*App).runNamed,
	"mic":          (*App).setMic,
	"mic.test":     (*App).testMic,
	"sounds":       (*App).setSounds,
	"updates":      (*App).setCheckUpdates,
	"install":      (*App).installUpdate,
	"speaker":      (*App).setSpeaker,
	"wake":         (*App).setWake,
	"carry":        (*App).setCarry,
	"key.save":     (*App).saveKey,
	"key.delete":   (*App).deleteKey,
	"key.defaults": (*App).restoreKeys,
	"connect":      (*App).connect,
	"pureplay":     (*App).setPureplay,
}

// act returns an error the page can show next to what was changed.
func (a *App) act(x *action) (err error) {
	do, ok := actions[x.Do]
	if !ok {
		return errors.New("unknown action")
	}
	a.update(func() { err = do(a, x) })
	return err
}

func (a *App) setPaused(x *action) error {
	a.paused = x.On
	return nil
}

func (a *App) runNamed(x *action) error {
	cmd, ok := a.book.Command(x.Name)
	if !ok {
		return errors.New("no such command")
	}
	a.run(cmd, "clicked on the page", time.Now())
	return nil
}

func (a *App) setMic(x *action) error {
	a.cfg.Mic = config.Mic{Browser: x.On, Name: x.Name}
	a.micSource, a.micProblem, a.level = "", "", 0
	if x.On {
		a.testUntil = time.Time{}
	}
	a.micOn = a.micWanted()
	a.save()
	poke(a.newBook) // the rest of a sentence would come from another microphone
	poke(a.micChanged)
	return nil
}

func (a *App) setSounds(x *action) error {
	a.cfg.Sounds = x.On
	a.save()
	return nil
}

func (a *App) setWake(x *action) error {
	wake := phrases.Clean(x.Name)
	if err := a.checkPhrase(wake); err != nil {
		return err
	}
	if _, taken := a.book.Command(wake); taken {
		return fmt.Errorf("“%s” is already a command", wake)
	}
	a.cfg.Wake, a.cfg.WakeChosen = wake, true
	a.save()
	a.rebuild()
	return nil
}

// setCarry takes a clubId as the name. 0 yards clears it.
func (a *App) setCarry(x *action) error {
	switch {
	case x.Yards < 0 || x.Yards > maxCarry:
		return fmt.Errorf("use a carry between 1 and %d yards, or leave it empty", maxCarry)
	case x.Yards == 0:
		delete(a.cfg.Carry, x.Name)
	default:
		a.cfg.Carry[x.Name] = x.Yards
	}
	a.save()
	return nil
}

// saveKey changes the command at an index, or adds one when there is none there.
func (a *App) saveKey(x *action) error {
	k := phrases.KeyCommand{Key: strings.ReplaceAll(strings.ToLower(x.Key), " ", "")}
	if err := keys.Check(k.Key); err != nil {
		return err
	}
	for _, p := range x.Phrases {
		if p = phrases.Clean(p); p == "" {
			continue
		}
		if err := a.checkPhrase(p); err != nil {
			return err
		}
		k.Phrases = append(k.Phrases, p)
	}
	if len(k.Phrases) == 0 {
		return errors.New("type what you want to say")
	}
	if err := a.checkFree(k.Phrases, x.Index); err != nil {
		return err
	}
	if a.hasKey(x.Index) {
		a.cfg.Keys[x.Index] = k
	} else {
		a.cfg.Keys = append(a.cfg.Keys, k)
	}
	a.save()
	a.rebuild()
	return nil
}

func (a *App) deleteKey(x *action) error {
	if a.hasKey(x.Index) {
		a.cfg.Keys = slices.Delete(a.cfg.Keys, x.Index, x.Index+1)
		a.save()
		a.rebuild()
	}
	return nil
}

func (a *App) restoreKeys(*action) error {
	a.cfg.Keys = phrases.DefaultKeys()
	a.save()
	a.rebuild()
	return nil
}

func (a *App) connect(*action) error {
	a.client.Reconnect()
	return nil
}

func (a *App) hasKey(index int) bool { return index >= 0 && index < len(a.cfg.Keys) }

// checkFree is whether no command but the one at this index uses any of the phrases.
func (a *App) checkFree(wanted []string, index int) error {
	for i, other := range a.cfg.Keys {
		for _, p := range wanted {
			if i != index && slices.Contains(other.Phrases, p) {
				return fmt.Errorf("“%s” already presses %s", p, keys.Name(other.Key))
			}
		}
	}
	for _, p := range wanted {
		if cmd, ok := a.book.Command(p); ok && cmd.Do != phrases.PressKey {
			return fmt.Errorf("“%s” is already a built-in command", p)
		}
	}
	return nil
}

func (a *App) checkPhrase(p string) error {
	words := strings.Fields(p)
	if len(words) == 0 || len(words) > maxPhraseWords {
		return errors.New("use between one and six words")
	}
	if a.known == nil {
		return errors.New("speech recognition is still starting, so try again in a moment")
	}
	for _, w := range words {
		if !a.known(w) {
			return fmt.Errorf("the speech model does not know “%s”; try another word, and spell out numbers", w)
		}
	}
	return nil
}
