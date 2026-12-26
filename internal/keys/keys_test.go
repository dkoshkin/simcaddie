// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package keys

import (
	"slices"
	"strings"
	"testing"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

func TestPickGame(t *testing.T) {
	for want, titles := range map[uintptr][]string{
		2: {"Pureplay Launcher", "Pureplay  "},
		1: {"Pureplay - St Andrews", "notes"},
		0: {"Pureplay Golf Help - Google Chrome", "Pureplay Launcher", "SimCaddie"},
	} {
		list := make([]window, 0, len(titles))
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
		if _, err := parse(k.Key); err != nil {
			t.Error(err)
		}
	}
}

func TestParse(t *testing.T) {
	got, err := parse("ctrl+m")
	if err != nil || !slices.Equal(got, []scanKey{{0x1d, false}, {0x32, false}}) {
		t.Errorf("ctrl+m: got %v, %v", got, err)
	}
	for key, part := range map[string]string{
		"banana": "do not know", "": "do not know", "ctrl": "one key", "m+y": "one key",
	} {
		if err := Check(key); err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("%q: got %v, want an error with %q", key, err, part)
		}
	}
}

func TestName(t *testing.T) {
	if got := Name("ctrl+m"); got != "Ctrl+M" {
		t.Errorf("got %q", got)
	}
}
