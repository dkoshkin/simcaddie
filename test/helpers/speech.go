// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package helpers

import (
	"bytes"
	"encoding/binary"
	"os"
	"strings"
	"testing"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

// Bag has clubs of every kind, with wedges named the way players do.
func Bag() []phrases.Club {
	return []phrases.Club{
		{ID: "d", Type: "Driver", Name: "Driver"},
		{ID: "4w", Type: "Wood4", Name: "4 Wood"},
		{ID: "4h", Type: "Hybrid4", Name: "4 Hybrid"},
		{ID: "5h", Type: "Hybrid5", Name: "5 Hybrid"},
		{ID: "6", Type: "Iron6", Name: "6 Iron"},
		{ID: "7", Type: "Iron7", Name: "7 Iron"},
		{ID: "8", Type: "Iron8", Name: "8 Iron"},
		{ID: "9", Type: "Iron9", Name: "9 Iron"},
		{ID: "pw", Type: "PitchingWedge", Name: "PW"},
		{ID: "gw", Type: "GapWedge", Name: "GW"},
		{ID: "52", Type: "GapWedge", Name: "52°"},
		{ID: "56", Type: "SandWedge", Name: "56°"},
		{ID: "p", Type: "Putter", Name: "Putter"},
	}
}

// Words is a text as the speech engine gives it when it is sure of every word.
func Words(text string) []phrases.Word {
	fields := strings.Fields(text)
	words := make([]phrases.Word, len(fields))
	for i, w := range fields {
		words[i] = phrases.Word{Text: w, Conf: 1, Start: float64(i), End: float64(i) + 0.3}
	}
	return words
}

// ReadWAV reads a sound file with one channel of 16 bits.
func ReadWAV(tb testing.TB, path string) (rate int, samples []int16) {
	tb.Helper()
	wav, err := os.ReadFile(path) //nolint:gosec // The test chose it.
	if err != nil {
		tb.Fatal(err)
	}
	_, data, found := bytes.Cut(wav, []byte("data"))
	if !found || len(data) < 4 {
		tb.Fatalf("no sound in %s", path)
	}
	data = data[4:] // after their size
	samples = make([]int16, len(data)/2)
	for i := range samples {
		samples[i] = int16(binary.LittleEndian.Uint16(data[2*i:])) //nolint:gosec // The same bits, as a signed number.
	}
	return int(binary.LittleEndian.Uint32(wav[24:])), samples
}
