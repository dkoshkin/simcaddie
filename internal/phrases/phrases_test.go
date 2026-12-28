// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package phrases

import (
	"slices"
	"strings"
	"testing"
)

func words(text string) (out []Word) {
	for i, w := range strings.Fields(text) {
		out = append(out, Word{w, 1, float64(i), float64(i) + 0.3})
	}
	return out
}

const driver = "Driver"

func anyWord(string) bool { return true }

func TestFind(t *testing.T) {
	b := New("jupiter", DefaultKeys(), sampleBag, anyWord)
	for want, texts := range map[string][]string{
		"7 Iron": {
			"jupiter seven iron", "[unk] jupiter seven iron", "jupiter [unk] seven iron",
			"jupiter give me the seven iron [unk]", "jupiter use seven iron", "jupiter using the seven iron",
			"jupiter switch to the seven iron",
		},
		driver:               {"jupiter switch to driver", "jupiter seven iron jupiter driver"},
		"52°":                {"jupiter fifty two"},
		"Mulligan":           {"jupiter take a mulligan"},
		"Aim a little left":  {"jupiter aim a little left"},
		"Aim a little right": {"jupiter move a little right"},
		"Aim left":           {"jupiter move left"},
		"Aim left 5":         {"jupiter aim left five", "jupiter aim left five yards"},
		"":                   {"jupiter seven iron driver", "jupiter seven", "seven iron"},
	} {
		for _, text := range texts {
			rest, _ := b.AfterWake(words(text))
			if cmd, _ := b.Find(TrimNoise(rest)); cmd.Label != want {
				t.Errorf("%q: got %q, want %q", text, cmd.Label, want)
			}
		}
	}
}

func TestResolve(t *testing.T) {
	b := New("jupiter", nil, sampleBag, anyWord)
	for phrase, want := range map[string]string{
		"gap wedge": "gw", "fifty two": "52", "sand wedge": "56", "pitching wedge": "pw", "four hybrid": "4h",
		"three wood": "", "lob wedge": "",
	} {
		if c, _ := b.commands[phrase].Resolve(sampleBag); c.ID != want {
			t.Errorf("%s: got %q, want %q", phrase, c.ID, want)
		}
	}
}

func TestResolveMiniDriver(t *testing.T) {
	mini, wood := Club{ID: "m", Type: driver, Name: "Mini Driver"}, Club{ID: "3w", Type: "Wood3", Name: "3 Wood"}
	bag := []Club{mini, {ID: "m3", Type: "Wood3", Name: "BRNR Mini"}, sampleBag[0], wood}
	b := New("jupiter", nil, bag, anyWord)
	for phrase, want := range map[string]string{"driver": "d", "mini driver": "m", "three wood": "3w"} {
		if c, _ := b.commands[phrase].Resolve(bag); c.ID != want {
			t.Errorf("%s: got %q, want %q", phrase, c.ID, want)
		}
	}
	if c, _ := b.commands["driver"].Resolve([]Club{mini, wood}); c.ID != "m" {
		t.Errorf("with only a mini driver: got %q", c.ID)
	}
}

func TestSayFor(t *testing.T) {
	b := New("jupiter", nil, sampleBag, anyWord)
	for _, c := range sampleBag {
		want := map[string]string{
			"d": "driver", "4w": "four wood", "gw": "gap wedge", "52": "fifty two", "56": "fifty six",
		}[c.ID]
		if got := b.SayFor(c, sampleBag); got == "" || want != "" && got != want {
			t.Errorf("%s: %q", c.Name, got)
		}
	}
}

func TestAim(t *testing.T) {
	// A 20 yard chip: "left" is 2 yards rather than 5, but a number is taken as said.
	if _, y := (Command{FeetRight: -aimNormal, Arg: aimScaled}).Aim(20); y != 2 {
		t.Error(y)
	}
	if deg, y := (Command{FeetRight: -15}).Aim(20); y != 5 || deg > 0 {
		t.Error(deg, y)
	}
}

// TestSameEveryTime matters because the order of the grammar can change what is recognized.
func TestSameEveryTime(t *testing.T) {
	first := New("jupiter", DefaultKeys(), sampleBag, anyWord).Grammar
	for range 20 {
		if again := New("jupiter", DefaultKeys(), sampleBag, anyWord).Grammar; again != first {
			t.Fatal("the grammar came out in a different order")
		}
	}
}

func TestUnknownWordsAreDropped(t *testing.T) {
	b := New("jupiter", nil, nil, func(w string) bool { return w != "putter" })
	if _, ok := b.Command("putter"); ok || !slices.Contains(b.Dropped, "putter") {
		t.Errorf("kept a phrase the model does not know; dropped %q", b.Dropped)
	}
	if strings.Contains(b.Grammar, "putter") {
		t.Error("the grammar has a word the model does not know")
	}
}

func TestSureness(t *testing.T) {
	said := words("aim a left")
	said[0].Conf, said[1].Conf = 0.7, 0.1 // small words do not count
	if got := Sureness(said); got != 0.7 {
		t.Errorf("got %v, want 0.7", got)
	}
}

func TestIsTalk(t *testing.T) {
	for text, want := range map[string]bool{
		"did you see that seven iron": true, "[unk] nice driver": true, "seven iron": false, "": false,
	} {
		if got := IsTalk(words(text)); got != want {
			t.Errorf("%q: got %v, want %v", text, got, want)
		}
	}
}

func TestAimResult(t *testing.T) {
	left := Command{FeetRight: -15}
	deg, _ := left.Aim(150)
	if got, want := left.AimResult(deg, 150), "Moved 5 yards left, for a target 150 yards away."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	foot := Command{FeetRight: 1, Arg: aimFeet}
	deg, _ = foot.Aim(100)
	if got, want := foot.AimResult(deg, 100), "Moved 1 foot right, for a target 100 yards away."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

var sampleBag = []Club{
	{ID: "d", Type: driver, Name: driver},
	{ID: "4w", Type: "Wood4", Name: "4 Wood"},
	{ID: "4h", Type: "Hybrid4", Name: "4 Hybrid"},
	{ID: "5h", Type: "Hybrid5", Name: "5 Hybrid"},
	{ID: "6", Type: "Iron6", Name: "6 Iron"},
	{ID: "7", Type: "Iron7", Name: "7 Iron"},
	{ID: "8", Type: "Iron8", Name: "8 Iron"},
	{ID: "9", Type: "Iron9", Name: "9 Iron"},
	{ID: "pw", Type: "PitchingWedge", Name: "PW"},
	{ID: "gw", Type: "GapWedge", Name: "GW"},
	{ID: "52", Type: "GapWedge", Name: "52°"},
	{ID: "56", Type: "SandWedge", Name: "56°"},
	{ID: "p", Type: "Putter", Name: "Putter"},
}

func TestSentence(t *testing.T) {
	for text, want := range map[string]string{
		"": "", "no such command": "No such command", "“driver” is already a command": "“driver” is already a command",
		"élan": "Élan",
	} {
		if got := Sentence(text); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}
