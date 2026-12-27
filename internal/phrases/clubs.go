// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package phrases

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Club is one in a player's bag, as Pureplay describes it.
type Club struct {
	ID    string `json:"clubId"`
	Type  string `json:"type"`
	Name  string `json:"name"`
	Owner string `json:"owner,omitempty"` // only in the saved settings
}

// clubPhrases has the clubs in the bags and the other common ones: without "five iron" to
// choose from, the recognizer would hear it as the closest club that is there. Rare clubs
// stay out, because every extra phrase is one more to mix up.
func clubPhrases(bag []Club) map[string]Command {
	out := map[string]Command{
		"driver":         {Do: SelectClub, Arg: "Driver", Label: "Driver"},
		"putter":         {Do: SelectClub, Arg: "Putter", Label: "Putter"},
		"pitching wedge": {Do: SelectClub, Arg: "PitchingWedge", Label: "Pitching Wedge"},
		"gap wedge":      {Do: SelectClub, Arg: "GapWedge", Label: "Gap Wedge"},
		"sand wedge":     {Do: SelectClub, Arg: "SandWedge", Label: "Sand Wedge"},
		"lob wedge":      {Do: SelectClub, Arg: "LobWedge", Label: "Lob Wedge"},
	}
	numbered := func(kind string, n int) {
		if n > 0 && n < 20 {
			cmd := Command{Do: SelectClub, Arg: fmt.Sprint(kind, n), Label: fmt.Sprint(n, " ", kind)}
			out[spell(n)+" "+strings.ToLower(kind)] = cmd
		}
	}
	loft := func(n int) {
		if n >= 40 && n < 70 {
			cmd := Command{Do: SelectLoft, Loft: n, Label: fmt.Sprint(n, "°")}
			out[spell(n)], out[spell(n)+" degree"], out[spell(n)+" wedge"] = cmd, cmd, cmd
		}
	}
	for kind, common := range map[string][]int{
		"Wood": {3, 4, 5, 7}, "Hybrid": {3, 4, 5, 6}, "Iron": {3, 4, 5, 6, 7, 8, 9},
	} {
		for _, n := range common {
			numbered(kind, n)
		}
		for _, c := range bag {
			if text, ok := strings.CutPrefix(c.Type, kind); ok {
				n, _ := strconv.Atoi(text)
				numbered(kind, n)
			}
		}
	}
	for _, c := range bag {
		loft(loftOf(c))
	}
	if len(bag) == 0 { // not seen yet
		for _, n := range []int{50, 52, 54, 56, 58, 60} {
			loft(n)
		}
	}
	return out
}

// loftOf is the loft in a wedge's name, or 0.
func loftOf(c Club) int {
	if !strings.HasSuffix(c.Type, "Wedge") {
		return 0
	}
	n, _ := strconv.Atoi(number.FindString(c.Name))
	return n
}

// Resolve finds the club a command means in a bag.
func (cmd Command) Resolve(bag []Club) (Club, bool) {
	i := slices.IndexFunc(bag, func(c Club) bool { return cmd.selects(c) && !cmd.isSecondChoice(c) })
	if i < 0 {
		i = slices.IndexFunc(bag, cmd.selects)
	}
	if i < 0 {
		return Club{}, false
	}
	return bag[i], true
}

// selects is whether a command can mean a club.
func (cmd Command) selects(c Club) bool {
	switch cmd.Do {
	case SelectNamed:
		return c.Name == cmd.Arg
	case SelectLoft:
		return loftOf(c) == cmd.Loft
	case SelectClub:
		return c.Type == cmd.Arg
	}
	return false
}

// isSecondChoice is whether a command rather means another club of the same type. "Gap wedge" means the
// one called that, before a "52". And "driver" means the full one, before a mini driver, which only its
// name tells apart.
func (cmd Command) isSecondChoice(c Club) bool {
	return cmd.Do == SelectClub && (loftOf(c) != 0 || mini.MatchString(c.Name))
}

// SayFor is the shortest phrase that selects this club.
func (b *Phrasebook) SayFor(c Club, bag []Club) string {
	best := ""
	for _, p := range sortedKeys(b.commands) {
		cmd := b.commands[p]
		if cmd.Do != SelectClub && cmd.Do != SelectLoft && cmd.Do != SelectNamed {
			continue
		}
		if got, ok := cmd.Resolve(bag); ok && got.ID == c.ID && (best == "" || len(p) < len(best)) {
			best = p
		}
	}
	return best
}
