// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"encoding/hex"
	"testing"
)

func TestEncodeWAV(t *testing.T) {
	want := "52494646" + "28000000" + "57415645" + // RIFF, the size of the rest, WAVE
		"666d7420" + "10000000" + "0100" + "0100" + "401f0000" + "803e0000" + "0200" + "1000" + // 8000 Hz, 16 bits
		"64617461" + "04000000" + "0100" + "ffff"
	if got := hex.EncodeToString(EncodeWAV([]int16{1, -1}, 8000)); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
