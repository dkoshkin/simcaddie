// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"slices"
	"testing"
	"time"
)

// TestMacSpeaker plays silence on the real speaker, both as the default and by its name.
func TestMacSpeaker(t *testing.T) {
	mac, err := apple()
	if err != nil {
		t.Fatal(err)
	}
	usual := mac.number(systemObject, propDefaultOutput)
	devices := mac.speakers()
	i := slices.IndexFunc(devices, func(d device) bool { return d.id == usual })
	if i < 0 {
		t.Skip("this Mac has no speaker")
	}
	for _, to := range []*device{nil, &devices[i]} {
		playSilence(t, mac, to)
	}
}

func playSilence(t *testing.T, mac *realMac, to *device) {
	t.Helper()
	start := time.Now()
	playing, shut, err := mac.play(to, EncodeWAV(make([]int16, toneRate/5), toneRate)) // 200 ms
	if err != nil {
		t.Fatal(err)
	}
	defer shut()
	for playing() {
		if time.Since(start) > toneTimeout {
			t.Fatal("it never ended")
		}
		time.Sleep(toneCheck)
	}
	if took := time.Since(start); took < 150*time.Millisecond {
		t.Errorf("ended after %v, before all of it was played", took)
	}
}
