// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package phrases

import (
	"fmt"
	"math"
)

// Aim works out the angle for a command, and the yards it comes to.
func (cmd Command) Aim(distance float64) (degrees, sideways float64) {
	sideways = math.Abs(float64(cmd.FeetRight)) / 3
	if cmd.Unit == aimScaled {
		// Without a number, a chip gets a smaller change than a full shot.
		sideways = min(sideways, distance*sideways/50)
	}
	degrees = math.Atan2(sideways, max(1, distance)) * 180 / math.Pi
	if cmd.FeetRight < 0 {
		degrees = -degrees
	}
	return degrees, sideways
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprint(n, " ", many)
}

// AimResult says what Pureplay did, from the angle it reports.
func (cmd Command) AimResult(degrees, distance float64) string {
	side := "right"
	if degrees < 0 {
		side = "left"
	}
	moved := math.Tan(math.Abs(degrees)*math.Pi/180) * distance
	amount := count(int(math.Round(moved)), "yard", "yards")
	if cmd.Unit == aimFeet || moved < 1.5 {
		amount = count(int(math.Round(moved*3)), "foot", "feet")
	}
	away := count(int(math.Round(distance)), "yard", "yards")
	return fmt.Sprintf("Moved %s %s, for a target %s away.", amount, side, away)
}
