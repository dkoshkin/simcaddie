// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"log"
	"os"
	"strings"
	"testing"
)

func TestTones(t *testing.T) {
	if bytes.Equal(tones()[0], tones()[1]) {
		t.Error("the sounds are the same")
	}
	for i, wav := range tones() {
		samples := make([]int16, (len(wav)-wavHeader)/2)
		if err := binary.Read(bytes.NewReader(wav[wavHeader:]), binary.LittleEndian, samples); err != nil {
			t.Fatal(err)
		}
		if got := len(samples) * 1000 / toneRate; got != 160 {
			t.Errorf("sound %d: %d ms", i, got)
		}
		loudest := int16(0)
		for _, v := range samples {
			loudest = max(loudest, v)
		}
		first, last := samples[0], samples[len(samples)-1]
		if loudest < 4000 || max(first, -first, last, -last) > 50 {
			t.Errorf("sound %d: loudest %d, starts at %d and ends at %d", i, loudest, first, last)
		}
	}
}

func TestPlayTone(t *testing.T) {
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	for i, good := range []bool{false, true} {
		played := 0
		play := func(got sound) error {
			played++
			if got.on != headset || !bytes.Equal(got.wav, tones()[i]) {
				t.Errorf("good %v played the other sound", good)
			}
			return nil
		}
		playTone(headset, good, play)
		if played != 1 || out.Len() > 0 {
			t.Errorf("good %v: played %d times, logged %q", good, played, out.String())
		}
	}
	playTone("", true, func(sound) error { return errors.New("no speaker") })
	if !strings.Contains(out.String(), "sound: no speaker") {
		t.Errorf("logged %q", out.String())
	}
}
