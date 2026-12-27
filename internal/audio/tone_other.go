// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build !windows && !darwin

package audio

type device struct {
	id   uint32
	name string
}

// noSpeaker is for systems other than Windows and Mac, where there are no sounds.
type noSpeaker struct{}

func systemSpeaker() (speaker, error) { return noSpeaker{}, nil }

func (noSpeaker) speakers() []device { return nil }

func (noSpeaker) play(*device, []byte) (playing func() bool, shut func(), err error) {
	return func() bool { return false }, func() {}, nil
}
