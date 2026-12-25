// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package phrases

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type Club struct {
	ID    string `json:"clubId"`
	Type  string `json:"type"`
	Name  string `json:"name"`
	Owner string `json:"owner,omitempty"` // only in Config.Bags
}

// clubPhrases has the clubs in the bags and the other common ones: without "five iron" to
// choose from, the recognizer would hear it as the closest club that is there. Rare clubs
// stay out, because every extra phrase is one more to mix up.
func clubPhrases(bag []Club) map[string]Order {
	out := map[string]Order{
		"driver":         {Do: "club", Arg: "Driver", Label: "Driver"},
		"putter":         {Do: "club", Arg: "Putter", Label: "Putter"},
		"pitching wedge": {Do: "club", Arg: "PitchingWedge", Label: "Pitching Wedge"},
		"gap wedge":      {Do: "club", Arg: "GapWedge", Label: "Gap Wedge"},
		"sand wedge":     {Do: "club", Arg: "SandWedge", Label: "Sand Wedge"},
		"lob wedge":      {Do: "club", Arg: "LobWedge", Label: "Lob Wedge"},
	}
	numbered := func(kind string, n int) {
		if n > 0 && n < 20 {
			out[spell(n)+" "+strings.ToLower(kind)] = Order{Do: "club", Arg: fmt.Sprint(kind, n), Label: fmt.Sprint(n, " ", kind)}
		}
	}
	loft := func(n int) {
		if n >= 40 && n < 70 {
			o := Order{Do: "loft", N: n, Label: fmt.Sprint(n, "°")}
			out[spell(n)], out[spell(n)+" degree"], out[spell(n)+" wedge"] = o, o, o
		}
	}
	for kind, common := range map[string][]int{"Wood": {3, 4, 5, 7}, "Hybrid": {3, 4, 5, 6}, "Iron": {3, 4, 5, 6, 7, 8, 9}} {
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

var number = regexp.MustCompile(`\d+`)

// loftOf is the loft in a wedge's name, or 0.
func loftOf(c Club) int {
	if !strings.HasSuffix(c.Type, "Wedge") {
		return 0
	}
	n, _ := strconv.Atoi(number.FindString(c.Name))
	return n
}

// Resolve finds the club an order means in a bag.
func (o Order) Resolve(bag []Club) (Club, bool) {
	var second *Club
	for i, c := range bag {
		switch o.Do {
		case "named":
			if c.Name == o.Arg {
				return c, true
			}
		case "loft":
			if loftOf(c) == o.N {
				return c, true
			}
		case "club":
			// "Gap wedge" means the one called that, before a "52" of the same type.
			if c.Type == o.Arg && loftOf(c) == 0 {
				return c, true
			}
			if c.Type == o.Arg && second == nil {
				second = &bag[i]
			}
		}
	}
	if second != nil {
		return *second, true
	}
	return Club{}, false
}

// sayFor is the shortest phrase that selects this club.
func (b *Phrasebook) sayFor(c Club, bag []Club) string {
	best := ""
	for _, p := range sortedKeys(b.orders) {
		o := b.orders[p]
		if o.Do != "club" && o.Do != "loft" && o.Do != "named" {
			continue
		}
		if got, ok := o.Resolve(bag); ok && got.ID == c.ID && (best == "" || len(p) < len(best)) {
			best = p
		}
	}
	return best
}
