// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"os"
	"path/filepath"
	"testing"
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
		if cfg, err := loadConfig(path); err != nil || cfg.Wake != want {
			t.Errorf("%s: %q, %v", saved, cfg.Wake, err)
		}
	}
}

func TestKeepOldFolder(t *testing.T) {
	home := t.TempDir()
	keepOldFolder(home) // nothing to carry over
	if err := os.Mkdir(filepath.Join(home, oldName), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, oldName, "config.json"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	keepOldFolder(home)
	if data, _ := os.ReadFile(filepath.Join(home, "SimCaddie", "config.json")); string(data) != "old" {
		t.Fatal("settings were lost")
	}
}
