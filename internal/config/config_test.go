// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dkoshkin/simcaddie/internal/phrases"
	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

func TestDefaultWakeWord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	for saved, want := range map[string]string{
		`{"wake":"jupiter"}`:                   "hey", // the old default, saved along with something else
		`{"wake":"jupiter","wakeChosen":true}`: "jupiter",
	} {
		if err := os.WriteFile(path, []byte(saved), 0o600); err != nil {
			t.Fatal(err)
		}
		if cfg, err := Load(path); err != nil || cfg.Wake != want {
			t.Errorf("%s: %q, %v", saved, cfg.Wake, err)
		}
	}
}

func TestKeepOldFolder(t *testing.T) {
	home := t.TempDir()
	KeepOldFolder(home) // nothing to carry over
	if err := os.Mkdir(filepath.Join(home, OldName), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, OldName, "config.json"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	KeepOldFolder(home)
	data, err := os.ReadFile(filepath.Join(home, Name, "config.json")) //nolint:gosec // A test's own folder.
	if err != nil || string(data) != "old" {
		t.Fatal("settings were lost")
	}
}

func TestDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "none.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Wake != DefaultWake || !cfg.Sounds || len(cfg.Keys) == 0 || cfg.Carry == nil {
		t.Errorf("%+v", cfg)
	}
}

// TestOldSettings reads a file as version 0.1 wrote it, and saves it again.
func TestOldSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	old := `{
  "token": "PPA-1",
  "wake": "rocket",
  "wakeChosen": true,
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
  }
}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Token: "PPA-1", Wake: "rocket", WakeChosen: true, Mic: Mic{Name: "USB Microphone"},
		Keys:  []phrases.KeyCommand{{Phrases: []string{"show the slopes"}, Key: "ctrl+p"}},
		Bags:  []phrases.Club{{ID: "7", Type: "Iron7", Name: "7 Iron", Owner: "Dimitri"}},
		Carry: map[string]int{"7": 140}, CheckUpdates: true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if token := got.TokenFor(pureplay.DefaultAddr); token != "PPA-1" {
		t.Errorf("would ask for approval again: %q", token)
	}
	if err := got.Save(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)                                             //nolint:gosec // A test's own folder.
	saved := strings.TrimSuffix(old, "\n}") + ",\n  \"checkUpdates\": true\n}" // the only field since then
	if err != nil || string(data) != saved {
		t.Errorf("saving changed the file: %s, %v", data, err)
	}
}
