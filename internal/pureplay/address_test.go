// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package pureplay_test

import (
	"testing"

	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

func TestPureplayAddress(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"":                    pureplay.DefaultAddr,
		"  ":                  pureplay.DefaultAddr,
		"localhost":           pureplay.DefaultAddr,
		"127.0.0.1":           pureplay.DefaultAddr,
		"192.168.1.50":        "192.168.1.50:9770",
		" 192.168.1.50:9771 ": "192.168.1.50:9771",
		"127.0.0.1:09770":     pureplay.DefaultAddr,
		"Sim-PC":              "sim-pc:9770",
		"sim_pc.local:80":     "sim_pc.local:80",
	} {
		if got, err := pureplay.Address(text); err != nil || got != want {
			t.Errorf("%q: got %q, %v, want %q", text, got, err, want)
		}
	}
	for _, text := range []string{
		"http://192.168.1.50", "ws://sim-pc:9770/", "192.168.1.50/", "::1", "[::1]:9770", "fe80::1",
		"192.168.1.50:", "192.168.1.50:0", "192.168.1.50:65536", "192.168.1.50:+80", "192.168.1.50:golf",
		"192.168.1", "192.168.1.500", "1234", "0.0.0.0", "sim pc", "sim..pc", ":9770", "sim-pc?", "-pc",
	} {
		if got, err := pureplay.Address(text); err == nil {
			t.Errorf("%q: accepted as %q", text, got)
		}
	}
}
