// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package audio has the sounds the app records and plays.
package audio

import "encoding/binary"

// EncodeWAV makes a mono 16-bit WAV file.
func EncodeWAV(samples []int16, rate int) []byte {
	le := binary.LittleEndian
	size := uint32(len(samples) * 2) //nolint:gosec // Recordings are seconds long.
	hz := uint32(rate)               //nolint:gosec // Rates are checked before anything is recorded.
	out := make([]byte, 0, 44+size)
	out = le.AppendUint32(append(out, "RIFF"...), 36+size)
	out = le.AppendUint32(append(out, "WAVEfmt "...), 16)
	out = le.AppendUint16(le.AppendUint16(out, 1), 1) // PCM, mono
	out = le.AppendUint32(le.AppendUint32(out, hz), hz*2)
	out = le.AppendUint16(le.AppendUint16(out, 2), 16)
	out = le.AppendUint32(append(out, "data"...), size)
	for _, v := range samples {
		out = le.AppendUint16(out, uint16(v)) //nolint:gosec // The same bits.
	}
	return out
}
