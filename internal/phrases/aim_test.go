// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package phrases

import (
	"testing"
)

func TestAim(t *testing.T) {
	// A 20 yard chip: "left" is 2 yards rather than 5, but a number is taken as said.
	if _, y := (Command{FeetRight: -aimNormal, Unit: aimScaled}).Aim(20); y != 2 {
		t.Error(y)
	}
	if deg, y := (Command{FeetRight: -15}).Aim(20); y != 5 || deg > 0 {
		t.Error(deg, y)
	}
}

func TestAimResult(t *testing.T) {
	left := Command{FeetRight: -15}
	deg, _ := left.Aim(150)
	if got, want := left.AimResult(deg, 150), "Moved 5 yards left, for a target 150 yards away."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	foot := Command{FeetRight: 1, Unit: aimFeet}
	deg, _ = foot.Aim(100)
	if got, want := foot.AimResult(deg, 100), "Moved 1 foot right, for a target 100 yards away."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
