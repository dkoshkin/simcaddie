// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"sync"
	"time"
)

const (
	toneCheck   = 20 * time.Millisecond // how often to look whether a sound has ended
	toneTimeout = 3 * time.Second       // for a speaker that never says so
)

// speaker is what playing a sound needs from the Mac.
type speaker interface {
	// play starts a sound. After it, shut has to be called, which also ends a sound that is still playing.
	play(wav []byte) (playing func() bool, shut func(), err error)
}

// player has the newest sound that is not played yet.
type player chan []byte

// macPlayer is started by the first sound.
var macPlayer = sync.OnceValues(func() (player, error) {
	mac, err := apple()
	if err != nil {
		return nil, err
	}
	p := make(player, 1)
	go p.run(mac)
	return p, nil
})

func playWAV(wav []byte) error {
	p, err := macPlayer()
	if err != nil {
		return err
	}
	p.play(wav)
	return nil
}

// play never waits, because the app holds its lock and opening a speaker can be slow.
func (p player) play(wav []byte) {
	for {
		select {
		case p <- wav:
			return
		default:
		}
		select {
		case <-p: // nobody needs the older one now
		default:
		}
	}
}

// run plays sounds until p is closed. The speaker is only open during a sound, so each one uses the
// speaker that is chosen in macOS by then.
func (p player) run(s speaker) {
	wav, ok := <-p
	for ok {
		playing, shut, err := s.play(wav)
		if err != nil {
			logTone(err)
			wav, ok = <-p
			continue
		}
		newer := p.waitFor(playing)
		shut()
		if wav = newer; wav == nil {
			wav, ok = <-p
		}
	}
}

// waitFor returns when the sound has ended, or early with the sound that replaces it.
func (p player) waitFor(playing func() bool) (newer []byte) {
	check := time.NewTicker(toneCheck)
	defer check.Stop()
	for end := time.Now().Add(toneTimeout); playing() && time.Now().Before(end); {
		select {
		case newer = <-p:
			return newer
		case <-check.C:
		}
	}
	return nil
}
