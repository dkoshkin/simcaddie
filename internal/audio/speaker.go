// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"fmt"
	"slices"
	"sync"
	"time"
)

const (
	toneCheck   = 20 * time.Millisecond // how often to look whether a sound has ended
	toneTimeout = 3 * time.Second       // for a speaker that never says so
)

// speaker is what playing a sound needs from the system.
type speaker interface {
	speakers() []device
	// play starts a sound, on the default device if to is nil. After it, shut has to be called, which also
	// ends a sound that is still playing.
	play(to *device, wav []byte) (playing func() bool, shut func(), err error)
}

// sound is what to play, and the name of the device to play it on. An empty name is the default one.
type sound struct {
	on  string
	wav []byte
}

// player has the newest sound that is not played yet.
type player chan sound

// startedPlayer is started by the first sound.
var startedPlayer = sync.OnceValues(func() (player, error) {
	s, err := systemSpeaker()
	if err != nil {
		return nil, err
	}
	p := make(player, 1)
	go p.run(s)
	return p, nil
})

func playSound(what sound) error {
	p, err := startedPlayer()
	if err != nil {
		return err
	}
	p.play(what)
	return nil
}

// Speakers names the output devices.
func Speakers() []string {
	s, err := systemSpeaker()
	if err != nil {
		return nil
	}
	devices := s.speakers()
	names := make([]string, len(devices))
	for i, d := range devices {
		names[i] = d.name
	}
	return names
}

// findSpeaker gives nil for the default device, which the system follows by itself.
func findSpeaker(s speaker, name string) (*device, error) {
	if name == "" {
		return nil, nil
	}
	devices := s.speakers()
	i := slices.IndexFunc(devices, func(d device) bool { return d.name == name })
	if i < 0 {
		return nil, fmt.Errorf("%s is unplugged", name)
	}
	return &devices[i], nil
}

// play never waits, because the app holds its lock and opening a speaker can be slow.
func (p player) play(what sound) {
	for {
		select {
		case p <- what:
			return
		default:
		}
		select {
		case <-p: // nobody needs the older one now
		default:
		}
	}
}

// run plays sounds until p is closed. The device is looked up and opened for each sound, so each one
// uses the default by then, and works again once the device is plugged in.
func (p player) run(s speaker) {
	what, ok := <-p
	for ok {
		newer, err := p.playOn(s, what)
		if err != nil {
			logTone(err)
		}
		if what = newer; what.wav == nil {
			what, ok = <-p
		}
	}
}

// playOn returns when the sound has ended, or early with the sound that replaces it.
func (p player) playOn(s speaker, what sound) (newer sound, err error) {
	to, err := findSpeaker(s, what.on)
	if err != nil {
		return sound{}, err
	}
	playing, shut, err := s.play(to, what.wav)
	if err != nil {
		return sound{}, err
	}
	defer shut()
	return p.waitFor(playing), nil
}

// waitFor returns when the sound has ended, or early with the sound that replaces it.
func (p player) waitFor(playing func() bool) (newer sound) {
	check := time.NewTicker(toneCheck)
	defer check.Stop()
	for end := time.Now().Add(toneTimeout); playing() && time.Now().Before(end); {
		select {
		case newer = <-p:
			return newer
		case <-check.C:
		}
	}
	return sound{}
}
