// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package keys

import (
	"errors"
	"slices"
	"sync"
	"time"
)

const (
	frontCheck  = 25 * time.Millisecond // how often to look whether the game is in front
	frontChecks = 20
	settleTime  = 100 * time.Millisecond // for the game to notice that it is in front
	downTime    = 30 * time.Millisecond  // after pressing each key
	holdTime    = 40 * time.Millisecond  // with all of them down
	upTime      = 20 * time.Millisecond  // after letting go of each key
)

// screen is what pressing a key needs from Windows.
type screen interface {
	windows() []window
	isFront(handle uintptr) bool
	// bringToFront asks Windows for it, which can refuse or take a moment.
	bringToFront(handle uintptr)
	// send presses a key, or lets go of it, in the window that is in front.
	send(k scanKey, up bool) error
}

var pressing sync.Mutex // one shortcut at a time

// press sends a shortcut to Pureplay, and never to any other window.
func press(s screen, key string) error {
	keys, err := parse(key)
	if err != nil {
		return err
	}
	pressing.Lock()
	defer pressing.Unlock()
	game, ok := pickGame(s.windows())
	if !ok {
		return errors.New("cannot find Pureplay’s window")
	}
	if !s.isFront(game) {
		s.bringToFront(game)
		if !waitForFront(s, game) {
			return errors.New("click on Pureplay once, then say it again")
		}
		time.Sleep(settleTime)
	}
	return sendKeys(s, keys)
}

func waitForFront(s screen, handle uintptr) bool {
	for range frontChecks {
		if s.isFront(handle) {
			return true
		}
		time.Sleep(frontCheck)
	}
	return s.isFront(handle)
}

// sendKeys presses the keys in order, and lets go of them in the opposite order.
func sendKeys(s screen, keys []scanKey) (err error) {
	for i, k := range keys {
		if err := s.send(k, false); err != nil {
			for _, held := range keys[:i] {
				_ = s.send(held, true) // do not leave Ctrl down
			}
			return err
		}
		time.Sleep(downTime)
	}
	time.Sleep(holdTime)
	for _, k := range slices.Backward(keys) {
		if upErr := s.send(k, true); upErr != nil {
			err = upErr // and let go of the others
		}
		time.Sleep(upTime)
	}
	return err
}
