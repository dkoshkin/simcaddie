// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"testing"
)

// TestRegistry uses a key of its own, which does not start anything.
func TestRegistry(t *testing.T) {
	const key RegistryKey = `Software\SimCaddieTest`
	t.Cleanup(func() { _ = reg("delete", `HKCU\`+string(key), "/f") })
	testStartup(t, key)
	const name, command = "Jos\u00e9", "\"C:\\Users\\Jos\u00e9\\simcaddie.exe\" -background"
	if err := key.Set(name, command); err != nil {
		t.Fatal(err)
	}
	if got, err := key.Get(name); err != nil || got != command {
		t.Errorf("got %q, %v, want %q", got, err, command)
	}
}
