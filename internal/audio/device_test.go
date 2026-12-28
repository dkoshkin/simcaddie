// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"slices"
	"testing"
)

func TestFindDevice(t *testing.T) {
	// The ids have a gap, as when Windows cannot describe one of its devices.
	devices := []device{{id: 0, uid: "a", name: desk}, {id: 2, uid: "b", name: headset}}
	if got, err := findDevice(devices, headset); err != nil || got != devices[1] {
		t.Errorf("found %+v (%v), want %+v", got, err, devices[1])
	}
	if _, err := findDevice(devices, "Speakers"); err == nil || err.Error() != "Speakers is unplugged" {
		t.Errorf("a device that is not there: %v", err)
	}
	if got := deviceNames(devices); !slices.Equal(got, []string{desk, headset}) {
		t.Errorf("names are %q", got)
	}
	if deviceNames(nil) == nil {
		t.Error("the page needs a list, also without devices")
	}
}
