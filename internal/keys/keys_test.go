// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package keys

import (
	"testing"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

func TestPickGame(t *testing.T) {
	for want, titles := range map[uintptr][]string{
		2: {"Pureplay Launcher", "Pureplay  "},
		1: {"Pureplay - St Andrews", "notes"},
		0: {"Pureplay Golf Help - Google Chrome", "Pureplay Launcher", "SimCaddie"},
	} {
		var list []window
		for i, s := range titles {
			list = append(list, window{uintptr(i + 1), s})
		}
		if got, _ := pickGame(list); got != want {
			t.Errorf("%q: got %d, want %d", titles, got, want)
		}
	}
}

func TestDefaultKeysAreValid(t *testing.T) {
	for _, k := range phrases.DefaultKeys() {
		if _, err := parseKey(k.Key); err != nil {
			t.Error(err)
		}
	}
}
