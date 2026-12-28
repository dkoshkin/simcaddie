// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build amd64 || arm64

package desktop

import (
	"testing"
)

// TestMenuMark only checks that Windows accepts the picture, not how it looks.
func TestMenuMark(t *testing.T) {
	bitmap := markBitmap()
	if bitmap == 0 {
		t.Fatal("Windows did not make the bitmap")
	}
	if ok, _, err := deleteObject.Call(bitmap); ok == 0 {
		t.Errorf("it is not a bitmap: %v", err)
	}
}
