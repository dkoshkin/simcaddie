// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package phrases

import (
	"fmt"
	"maps"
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

// putter is its type, and what the page calls it.
const putter = "Putter"

// IsPutter is whether this is a putter.
func (c Club) IsPutter() bool { return c.Type == putter }

// commonClubs are understood even when they are not in a bag: without "five iron" to choose from, the
// recognizer would hear it as the closest club that is there. Rare clubs are only added for a bag that
// has them, because every extra phrase is one more to mix up.
var commonClubs = map[string][]int{
	"Wood":   {3, 4, 5, 7},
	"Hybrid": {3, 4, 5, 6},
	"Iron":   {3, 4, 5, 6, 7, 8, 9},
}

// commonLofts are for when no bag was seen yet.
var commonLofts = []int{50, 52, 54, 56, 58, 60}

// clubTable has the command for each phrase that selects a club.
type clubTable map[string]Command

// clubPhrases has the clubs in the bags and the other common ones.
func clubPhrases(bag []Club) clubTable {
	t := clubTable{
		"driver":         {Do: SelectClub, Arg: "Driver", Label: "Driver"},
		"putter":         {Do: SelectClub, Arg: putter, Label: putter},
		"pitching wedge": {Do: SelectClub, Arg: "PitchingWedge", Label: "Pitching Wedge"},
		"gap wedge":      {Do: SelectClub, Arg: "GapWedge", Label: "Gap Wedge"},
		"sand wedge":     {Do: SelectClub, Arg: "SandWedge", Label: "Sand Wedge"},
		"lob wedge":      {Do: SelectClub, Arg: "LobWedge", Label: "Lob Wedge"},
	}
	for kind, numbers := range commonClubs {
		for _, n := range numbers {
			t.addNumbered(kind, n)
		}
	}
	for _, c := range bag {
		if kind, n := splitType(c.Type); commonClubs[kind] != nil {
			t.addNumbered(kind, n)
		}
		t.addLoft(loftOf(c))
	}
	if len(bag) == 0 {
		for _, n := range commonLofts {
			t.addLoft(n)
		}
	}
	return t
}

// addNumbered adds a club such as "seven iron", unless the number makes no sense.
func (t clubTable) addNumbered(kind string, n int) {
	if n > 0 && n < 20 {
		t[spell(n)+" "+strings.ToLower(kind)] = Command{
			Do: SelectClub, Arg: fmt.Sprint(kind, n), Label: fmt.Sprint(n, " ", kind),
		}
	}
}

// addLoft adds the ways to say a wedge's loft, unless it makes no sense.
func (t clubTable) addLoft(n int) {
	if n >= 40 && n < 70 {
		cmd := Command{Do: SelectLoft, Loft: n, Label: fmt.Sprint(n, "°")}
		t[spell(n)], t[spell(n)+" degree"], t[spell(n)+" wedge"] = cmd, cmd, cmd
	}
}

// splitType splits a type such as Iron7. The number is 0 when there is none.
func splitType(clubType string) (kind string, n int) {
	kind = strings.TrimRight(clubType, "0123456789")
	n, _ = strconv.Atoi(clubType[len(kind):])
	return kind, n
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
	case SelectID:
		return c.ID == cmd.Arg
	case SelectNamed:
		return c.Name == cmd.Arg
	case SelectLoft:
		return loftOf(c) == cmd.Loft
	case SelectClub:
		return c.Type == cmd.Arg
	}
	return false
}

// Step is the club some steps along a bag from the one with this ID. The putter is not part of it. There is
// none past either end, or when that club is not in the bag.
func Step(bag []Club, id string, by int) (Club, bool) {
	clubs := slices.DeleteFunc(slices.Clone(bag), Club.IsPutter)
	i := slices.IndexFunc(clubs, func(c Club) bool { return c.ID == id })
	if to := i + by; i >= 0 && to >= 0 && to < len(clubs) {
		return clubs[to], true
	}
	return Club{}, false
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
	for _, p := range slices.Sorted(maps.Keys(b.commands)) {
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
