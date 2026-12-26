// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package keys presses Pureplay's keyboard shortcuts.
package keys

import (
	"fmt"
	"strings"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

// scanKey is a key's place on the keyboard, which games read rather than the letter.
type scanKey struct {
	code     uint16
	extended bool
}

// scanKeys has the name of every key a command can press. Neither the standard library nor
// golang.org/x/sys can read a shortcut like "ctrl+m" or give a key's scan code.
var scanKeys = func() map[string]scanKey {
	keys := map[string]scanKey{
		"esc": {0x01, false}, "tab": {0x0f, false}, "enter": {0x1c, false}, "ctrl": {0x1d, false},
		"shift": {0x2a, false}, "alt": {0x38, false}, "space": {0x39, false}, "backspace": {0x0e, false},
		"minus": {0x0c, false}, "equals": {0x0d, false}, "numminus": {0x4a, false}, "numplus": {0x4e, false},
		"up": {0x48, true}, "down": {0x50, true}, "left": {0x4b, true}, "right": {0x4d, true},
		"home": {0x47, true}, "end": {0x4f, true}, "pageup": {0x49, true}, "pagedown": {0x51, true},
		"insert": {0x52, true}, "delete": {0x53, true}, "f11": {0x57, false}, "f12": {0x58, false},
	}
	row := func(first uint16, letters string) {
		for i, c := range letters {
			keys[string(c)] = scanKey{first + uint16(i), false}
		}
	}
	row(0x02, "1234567890")
	row(0x10, "qwertyuiop")
	row(0x1e, "asdfghjkl")
	row(0x2c, "zxcvbnm")
	for i := range 10 {
		keys[fmt.Sprint("f", i+1)] = scanKey{0x3b + uint16(i), false}
	}
	return keys
}()

// parse reads a shortcut like "ctrl+m".
func parse(key string) ([]scanKey, error) {
	var out []scanKey
	names := strings.Split(key, "+")
	for i, name := range names {
		k, ok := scanKeys[name]
		if !ok {
			//nolint:staticcheck // “I” is always a capital.
			return nil, fmt.Errorf("I do not know the key “%s”; use one like Y, F3 or Ctrl+M", name)
		}
		modifier := name == "ctrl" || name == "shift" || name == "alt"
		if modifier == (i == len(names)-1) {
			return nil, fmt.Errorf("use one key, with Ctrl, Shift or Alt before it if needed")
		}
		out = append(out, k)
	}
	return out, nil
}

// Check returns what is wrong with a shortcut like "ctrl+m", in words for the player.
func Check(key string) error {
	_, err := parse(key)
	return err
}

// Name is how a shortcut is written for people: "Ctrl+M".
func Name(key string) string {
	parts := strings.Split(key, "+")
	for i, p := range parts {
		parts[i] = phrases.Sentence(p)
	}
	return strings.Join(parts, "+")
}

type window struct {
	handle uintptr
	title  string
}

// pickGame finds Pureplay's own window, not its launcher or a web page about it.
func pickGame(windows []window) (uintptr, bool) {
	for _, w := range windows {
		if strings.EqualFold(strings.TrimSpace(w.title), "Pureplay") {
			return w.handle, true
		}
	}
	for _, w := range windows {
		t := strings.ToLower(strings.TrimSpace(w.title))
		browser := strings.Contains(t, "chrome") || strings.Contains(t, "edge") || strings.Contains(t, "firefox")
		if strings.HasPrefix(t, "pureplay") && !strings.Contains(t, "launcher") && !browser {
			return w.handle, true
		}
	}
	return 0, false
}
