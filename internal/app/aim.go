// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"encoding/json"
	"log"
	"math"

	"github.com/dkoshkin/simcaddie/internal/phrases"
	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

const (
	metresPerYard = 0.9144
	longestAim    = 250 // yards: from further out, the hole is not what you aim at
	usualAim      = 150 // yards, when Pureplay has not said how far it is
)

func (a *App) nudgeAim(cmd phrases.Command, e *Entry) {
	distance := float64(usualAim)
	if p := a.active(); p != nil {
		distance = aimYards(p, a.cfg.Carry)
	}
	degrees, _ := cmd.Aim(distance)
	a.command(pureplay.NudgeAim, map[string]any{"deltaDeg": degrees}, e, func(reply pureplay.Reply) string {
		var r struct {
			DeltaDeg *float64 `json:"deltaDeg"`
		}
		if json.Unmarshal(reply.Data, &r) == nil && r.DeltaDeg != nil {
			degrees = *r.DeltaDeg
		}
		log.Printf("aim: %.2f degrees at %.0f yards", degrees, distance)
		return cmd.AimResult(degrees, distance)
	})
}

// aimYards is how far away the player is aiming. Pureplay only shares the aim itself with
// apps it has approved, so without it this goes by the hole, or by the club's carry when that
// is known and does not reach. Pureplay places the aim by the club too.
func aimYards(p *pureplay.Player, carry map[string]int) float64 {
	if len(p.Ball) == 3 && len(p.Aim) == 3 {
		if d := math.Hypot(p.Aim[0]-p.Ball[0], p.Aim[1]-p.Ball[1]) / metresPerYard; d > 1 {
			return d
		}
	}
	reach := 0.0
	if p.ClubID != nil {
		reach = float64(carry[*p.ClubID])
	}
	hole := 0.0
	if p.Distance != nil {
		hole = *p.Distance / metresPerYard
	}
	switch {
	case hole > 0 && reach > 0:
		return min(hole, reach)
	case hole > 0:
		return min(hole, longestAim)
	case reach > 0:
		return reach
	}
	return usualAim
}
