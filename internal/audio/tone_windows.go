// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build amd64 || arm64

package audio

import (
	"errors"
	"unsafe"
)

var playSound = winmm.NewProc("PlaySoundW")

const sndAsync, sndMemory, sndNoDefault = 1, 4, 2

func playWAV(wav []byte) error {
	//nolint:gosec // System calls need unsafe pointers.
	ok, _, _ := playSound.Call(uintptr(unsafe.Pointer(&wav[0])), 0, sndAsync|sndMemory|sndNoDefault)
	if ok == 0 {
		return errors.New("Windows could not play it") //nolint:staticcheck // It is a name.
	}
	return nil
}
