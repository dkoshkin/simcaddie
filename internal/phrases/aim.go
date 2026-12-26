// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package phrases

import (
	"fmt"
	"math"
)

// Pureplay turns the aim by an angle, but golfers think in yards at the target, so amounts
// are yards or feet sideways at the distance being aimed at.
const (
	aimNormal = 15 // feet, for "aim left"
	aimLittle = 6  // feet, for "aim a little left"
	aimScaled = "scaled"
	aimFeet   = "feet" // asked for in feet, so answered in feet
)

// Aim works out the angle for a command, and the yards it comes to.
func (cmd Command) Aim(distance float64) (degrees, sideways float64) {
	sideways = math.Abs(float64(cmd.FeetRight)) / 3
	if cmd.Arg == aimScaled {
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
	if cmd.Arg == aimFeet || moved < 1.5 {
		amount = count(int(math.Round(moved*3)), "foot", "feet")
	}
	away := count(int(math.Round(distance)), "yard", "yards")
	return fmt.Sprintf("Moved %s %s, for a target %s away.", amount, side, away)
}
