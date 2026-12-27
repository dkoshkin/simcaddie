// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"log"
	"math"
	"sync"
)

const (
	toneRate  = 22050
	wavHeader = 44 // bytes before the samples that EncodeWAV writes
)

// tones are the low and the high sound. They are kept for the whole run.
var tones = sync.OnceValue(func() [2][]byte { return [2][]byte{tone(330, 247), tone(784, 1047)} })

func tone(notes ...float64) []byte {
	const n = toneRate * 80 / 1000 // samples in a note
	x := make([]int16, 0, n*len(notes))
	for _, hz := range notes {
		for i := range n {
			fade := math.Sin(math.Pi * float64(i) / float64(n))
			x = append(x, int16(5000*fade*math.Sin(2*math.Pi*hz*float64(i)/toneRate)))
		}
	}
	return EncodeWAV(x, toneRate)
}

// PlayTone plays a short sound: a higher one when a command is understood, and a lower one when
// it is not. It does not wait for the sound, and a new sound replaces one that is still playing.
// An empty name is the default output device.
func PlayTone(speaker string, good bool) { playTone(speaker, good, playSound) }

func playTone(speaker string, good bool, play func(sound) error) {
	wav := tones()[0]
	if good {
		wav = tones()[1]
	}
	if err := play(sound{speaker, wav}); err != nil {
		logTone(err)
	}
}

func logTone(err error) { log.Printf("sound: %v", err) }
