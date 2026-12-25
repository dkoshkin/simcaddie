// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

// Config is everything kept between runs.
type Config struct {
	Token      string         `json:"token"` // from Pureplay, sent back on every connection
	Wake       string         `json:"wake"`
	WakeChosen bool           `json:"wakeChosen"` // false while it is only the default
	Mic        Mic            `json:"mic"`
	Sounds     bool           `json:"sounds"`
	Keys       []phrases.KeyCommand   `json:"keys"`
	Bags       []phrases.Club         `json:"clubs"` // last clubs Pureplay sent, for their names
	Carry      map[string]int `json:"carry"` // yards by clubId, for the clubs the player filled in
}

type Mic struct {
	Browser bool   `json:"browser"` // use the web page's microphone, not Windows'
	Name    string `json:"name"`    // "" is the default microphone
}

const defaultWake = "hey"

func loadConfig(path string) (Config, error) {
	cfg := Config{Wake: defaultWake, Carry: map[string]int{}, Sounds: true, Keys: phrases.DefaultKeys()}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	cfg.Keys = nil // or saved commands would be merged into the defaults
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("read %s: %w", path, err)
	}
	if !cfg.WakeChosen {
		cfg.Wake = defaultWake // the default used to be another word
	}
	if cfg.Carry == nil {
		cfg.Carry = map[string]int{}
	}
	return cfg, nil
}

func saveConfig(path string, cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

const oldName = "SimVoice" // what the app was called first

// keepOldFolder carries settings over from before the app was renamed.
func keepOldFolder(home string) {
	from, to := filepath.Join(home, oldName), filepath.Join(home, "SimCaddie")
	if _, err := os.Stat(to); err == nil {
		return
	}
	if err := os.Rename(from, to); err != nil && !os.IsNotExist(err) {
		log.Printf("settings were not carried over from %s: %v", from, err)
	}
}
