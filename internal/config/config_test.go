// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/dkoshkin/simcaddie/internal/phrases"
	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

const token = "PPA-1" // in the files below

func TestDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "none.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Wake != DefaultWake || !cfg.Sounds || len(cfg.Keys) == 0 || cfg.Carry == nil {
		t.Errorf("%+v", cfg)
	}
}

// TestSettingsFile reads a file and saves it again, which must not change it.
func TestSettingsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	file := `{
  "token": "PPA-1",
  "wake": "rocket",
  "mic": {
    "browser": false,
    "name": "USB Microphone"
  },
  "sounds": false,
  "keys": [
    {
      "phrases": [
        "show the slopes"
      ],
      "key": "ctrl+p"
    }
  ],
  "clubs": [
    {
      "clubId": "7",
      "type": "Iron7",
      "name": "7 Iron",
      "owner": "Dimitri"
    }
  ],
  "carry": {
    "7": 140
  },
  "checkUpdates": false,
  "autoUpdate": false,
  "triedUpdate": "0.2.0"
}`
	if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Token: token, Wake: "rocket", Mic: Mic{Name: "USB Microphone"},
		Keys:  []phrases.KeyCommand{{Phrases: []string{"show the slopes"}, Key: "ctrl+p"}},
		Bags:  []phrases.Club{{ID: "7", Type: "Iron7", Name: "7 Iron", Owner: "Dimitri"}},
		Carry: map[string]int{"7": 140}, TriedUpdate: "0.2.0",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := got.TokenFor(pureplay.DefaultAddr); got != token {
		t.Errorf("would ask for approval again: %q", got)
	}
	if err := got.Save(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path) //nolint:gosec // A test's own folder.
	if err != nil || string(data) != file {
		t.Errorf("saving changed the file: %s, %v", data, err)
	}
}

// TestOldSettings has a file from before automatic updates.
func TestOldSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	const file = `{"token": "PPA-1", "wake": "rocket", "sounds": true, "checkUpdates": false}`
	if err := os.WriteFile(path, []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{Token: token, Wake: "rocket", Sounds: true, Carry: map[string]int{}, AutoUpdate: true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
