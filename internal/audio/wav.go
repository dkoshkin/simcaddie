// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package audio has the microphone, and the sounds the app plays.
package audio

import "encoding/binary"

const wavHeader = 44 // bytes before the samples

// EncodeWAV makes a mono 16-bit WAV file.
func EncodeWAV(samples []int16, rate int) []byte {
	le := binary.LittleEndian
	size := uint32(len(samples) * 2) //nolint:gosec // Sounds are seconds long.
	hz := uint32(rate)               //nolint:gosec // Rates are fixed.
	out := make([]byte, 0, wavHeader+size)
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
