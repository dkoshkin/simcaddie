// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"bytes"
	"image/png"
	"testing"
)

func TestIcon(t *testing.T) {
	seen := map[string]Icon{}
	for _, kind := range []Icon{Idle, Good, Problem} {
		data := iconPNG(iconColors[kind])
		if _, err := png.Decode(bytes.NewReader(data)); err != nil {
			t.Errorf("icon %v: %v", kind, err)
		}
		if other, ok := seen[string(data)]; ok {
			t.Errorf("icons %v and %v look the same", kind, other)
		}
		seen[string(data)] = kind
	}
}
