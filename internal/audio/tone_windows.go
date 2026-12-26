// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build amd64 || arm64

//nolint:gosec // System calls need unsafe pointers.
package audio

import (
	"math"
	"sync"
	"unsafe"
)

var playSound = winmm.NewProc("PlaySoundW")

const sndAsync, sndMemory, sndNoDefault = 1, 4, 2

// tones are kept for the whole run, because Windows plays them from this memory.
var tones = sync.OnceValue(func() [2][]byte { return [2][]byte{tone(330, 247), tone(784, 1047)} })

func tone(notes ...float64) []byte {
	const rate = 22050
	const n = rate * 80 / 1000 // samples in a note
	x := make([]int16, 0, n*len(notes))
	for _, hz := range notes {
		for i := range n {
			fade := math.Sin(math.Pi * float64(i) / float64(n))
			x = append(x, int16(5000*fade*math.Sin(2*math.Pi*hz*float64(i)/rate)))
		}
	}
	return EncodeWAV(x, rate)
}

// PlayTone plays a short sound: a higher one when a command is understood, and a lower one when
// it is not.
func PlayTone(good bool) {
	t := tones()[0]
	if good {
		t = tones()[1]
	}
	_, _, _ = playSound.Call(uintptr(unsafe.Pointer(&t[0])), 0, sndAsync|sndMemory|sndNoDefault)
}
