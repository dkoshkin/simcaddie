// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package phrases

import (
	"strings"
	"testing"
)

func words(text string) (out []Word) {
	for i, w := range strings.Fields(text) {
		out = append(out, Word{w, 1, float64(i), float64(i) + 0.3})
	}
	return out
}

func TestFind(t *testing.T) {
	b := newPhrasebook("jupiter", defaultKeys(), sampleBag, func(string) bool { return true })
	for text, want := range map[string]string{
		"jupiter seven iron":                   "7 Iron",
		"[unk] jupiter seven iron":             "7 Iron",
		"jupiter [unk] seven iron":             "7 Iron",
		"jupiter give me the seven iron [unk]": "7 Iron",
		"jupiter fifty two":                    "52°",
		"jupiter take a mulligan":              "Mulligan",
		"jupiter aim a little left":            "Aim a little left",
		"jupiter move a little right":          "Aim a little right",
		"jupiter move left":                    "Aim left",
		"jupiter aim left five":                "Aim left 5",
		"jupiter aim left five yards":          "Aim left 5",
		"jupiter use seven iron":               "7 Iron",
		"jupiter using the seven iron":         "7 Iron",
		"jupiter switch to driver":             "Driver",
		"jupiter switch to the seven iron":     "7 Iron",
		"jupiter seven iron jupiter driver":    "Driver",
		"jupiter seven iron driver":            "",
		"jupiter seven":                        "",
		"seven iron":                           "",
	} {
		rest, _ := b.AfterWake(words(text))
		if o, _ := b.Find(trimNoise(rest)); o.Label != want {
			t.Errorf("%q: got %q, want %q", text, o.Label, want)
		}
	}
}

func TestResolve(t *testing.T) {
	b := newPhrasebook("jupiter", nil, sampleBag, func(string) bool { return true })
	for phrase, want := range map[string]string{
		"gap wedge": "gw", "fifty two": "52", "sand wedge": "56", "pitching wedge": "pw", "four hybrid": "4h", "three wood": "", "lob wedge": "",
	} {
		if c, _ := b.orders[phrase].Resolve(sampleBag); c.ID != want {
			t.Errorf("%s: got %q, want %q", phrase, c.ID, want)
		}
	}
}

func TestSayFor(t *testing.T) {
	b := newPhrasebook("jupiter", nil, sampleBag, func(string) bool { return true })
	for _, c := range sampleBag {
		want := map[string]string{"d": "driver", "4w": "four wood", "gw": "gap wedge", "52": "fifty two", "56": "fifty six"}[c.ID]
		if got := b.sayFor(c, sampleBag); got == "" || want != "" && got != want {
			t.Errorf("%s: %q", c.Name, got)
		}
	}
}

func TestAim(t *testing.T) {
	// A 20 yard chip: "left" is 2 yards rather than 5, but a number is taken as said.
	if _, y := (Order{N: -aimNormal, Arg: aimScaled}).Aim(20); y != 2 {
		t.Error(y)
	}
	if deg, y := (Order{N: -15}).Aim(20); y != 5 || deg > 0 {
		t.Error(deg, y)
	}
}

var sampleBag = []Club{
	{ID: "d", Type: "Driver", Name: "Driver"}, {ID: "4w", Type: "Wood4", Name: "4 Wood"}, {ID: "4h", Type: "Hybrid4", Name: "4 Hybrid"}, {ID: "5h", Type: "Hybrid5", Name: "5 Hybrid"},
	{ID: "6", Type: "Iron6", Name: "6 Iron"}, {ID: "7", Type: "Iron7", Name: "7 Iron"}, {ID: "8", Type: "Iron8", Name: "8 Iron"}, {ID: "9", Type: "Iron9", Name: "9 Iron"},
	{ID: "pw", Type: "PitchingWedge", Name: "PW"}, {ID: "gw", Type: "GapWedge", Name: "GW"}, {ID: "52", Type: "GapWedge", Name: "52°"}, {ID: "56", Type: "SandWedge", Name: "56°"},
	{ID: "p", Type: "Putter", Name: "Putter"},
}
