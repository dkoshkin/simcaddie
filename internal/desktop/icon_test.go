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

func TestMark(t *testing.T) {
	for _, n := range []int{15, 16, 32} {
		img := mark(n)
		if size := img.Bounds().Size(); size.X != n || size.Y != n {
			t.Fatalf("%d pixels: got %v", n, size)
		}
		if got := img.RGBAAt(n/2, n/2); got != markColor {
			t.Errorf("%d pixels: the middle is %v", n, got)
		}
		if got := img.RGBAAt(0, 0); got.A != 0 {
			t.Errorf("%d pixels: the corner is %v", n, got)
		}
	}
}
