// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package config keeps the player's settings between runs.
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
	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

// Config is everything kept between runs.
type Config struct {
	Token      string               `json:"token"`              // from Pureplay on this computer, sent on every connection
	Pureplay   string               `json:"pureplay,omitempty"` // host:port, or "" for this computer
	Tokens     map[string]string    `json:"tokens,omitempty"`   // by host:port, for Pureplay anywhere else
	Wake       string               `json:"wake"`
	WakeChosen bool                 `json:"wakeChosen"` // false while it is only the default
	Mic        Mic                  `json:"mic"`
	Sounds     bool                 `json:"sounds"`
	Speaker    string               `json:"speaker,omitempty"` // the output device, or "" for the default one
	Keys       []phrases.KeyCommand `json:"keys"`
	Bags       []phrases.Club       `json:"clubs"` // last clubs Pureplay sent, for their names
	Carry      map[string]int       `json:"carry"` // yards by clubId, for the clubs the player filled in

	CheckUpdates bool `json:"checkUpdates"`
}

// Mic is the chosen microphone.
type Mic struct {
	Browser bool   `json:"browser"` // use the web page's microphone, not the PC's own
	Name    string `json:"name"`    // "" is the default microphone
}

// DefaultWake is the wake word until the player chooses one.
const DefaultWake = "hey"

// Load reads the settings, or gives the defaults when there are none yet.
func Load(path string) (Config, error) {
	cfg := Config{
		Wake: DefaultWake, Carry: map[string]int{}, Sounds: true, Keys: phrases.DefaultKeys(), CheckUpdates: true,
	}
	data, err := os.ReadFile(path) //nolint:gosec // The app's own settings file.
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
		cfg.Wake = DefaultWake // the default used to be another word
	}
	if cfg.Carry == nil {
		cfg.Carry = map[string]int{}
	}
	return cfg, nil
}

// TokenFor is the token that Pureplay at an address gave us, or "".
func (c *Config) TokenFor(addr string) string {
	if addr == pureplay.DefaultAddr {
		return c.Token
	}
	return c.Tokens[addr]
}

// SetToken keeps the token for an address, or forgets it with "".
func (c *Config) SetToken(addr, token string) {
	switch {
	case addr == pureplay.DefaultAddr:
		c.Token = token
	case token == "":
		delete(c.Tokens, addr)
	default:
		if c.Tokens == nil {
			c.Tokens = map[string]string{}
		}
		c.Tokens[addr] = token
	}
}

// Save replaces the settings file in one step, so a crash cannot leave half of one.
func (c *Config) Save(path string) error {
	data, _ := json.MarshalIndent(c, "", "  ") // these types always encode
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

const (
	// Name is what the app calls its folders and its entry in Windows' startup list.
	Name = "simcaddie"
	// OldName is what the app was called first.
	OldName = "SimVoice"
)

// KeepOldFolder carries settings over from before the app was renamed.
func KeepOldFolder(home string) {
	from, to := filepath.Join(home, OldName), filepath.Join(home, Name)
	if _, err := os.Stat(to); err == nil {
		return
	}
	if err := os.Rename(from, to); err != nil && !os.IsNotExist(err) {
		log.Printf("settings were not carried over from %s: %v", from, err)
	}
}
