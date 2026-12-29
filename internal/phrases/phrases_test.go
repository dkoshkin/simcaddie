// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package phrases_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/dkoshkin/simcaddie/internal/phrases"
	"github.com/dkoshkin/simcaddie/test/helpers"
)

const driver = "Driver"

func anyWord(string) bool { return true }

func TestFind(t *testing.T) {
	b := phrases.New("jupiter", phrases.DefaultKeys(), helpers.Bag(), anyWord)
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
		"More club":          {"jupiter more club", "jupiter [unk] more club"},
		"Less club":          {"jupiter less club"},
		"": {
			"jupiter seven iron driver", "jupiter seven", "seven iron", "jupiter club", "jupiter more", "jupiter less",
			"jupiter more club seven iron", "more club",
		},
	} {
		for _, text := range texts {
			rest, _ := b.AfterWake(helpers.Words(text))
			if cmd, _ := b.Find(phrases.TrimNoise(rest)); cmd.Label != want {
				t.Errorf("%q: got %q, want %q", text, cmd.Label, want)
			}
		}
	}
}

func TestResolve(t *testing.T) {
	b := phrases.New("jupiter", nil, helpers.Bag(), anyWord)
	for phrase, want := range map[string]string{
		"gap wedge": "gw", "fifty two": "52", "sand wedge": "56", "pitching wedge": "pw", "four hybrid": "4h",
		"three wood": "", "lob wedge": "",
	} {
		cmd, _ := b.Command(phrase)
		if c, _ := cmd.Resolve(helpers.Bag()); c.ID != want {
			t.Errorf("%s: got %q, want %q", phrase, c.ID, want)
		}
	}
}

func TestStep(t *testing.T) {
	var bag []phrases.Club // with the putter in the middle
	var ids []string       // without it
	for _, c := range helpers.Bag() {
		if !c.IsPutter() {
			bag, ids = append(bag, c), append(ids, c.ID)
		}
	}
	bag = slices.Insert(bag, 5, phrases.Club{ID: "p", Type: "Putter", Name: "Putter"})
	for _, by := range []int{1, -1} {
		id := ids[0]
		got := []string{id}
		for {
			c, ok := phrases.Step(bag, id, by)
			if !ok {
				break
			}
			id = c.ID
			got = append(got, id)
		}
		if !slices.Equal(got, ids) {
			t.Errorf("by %d: got %q, want %q", by, got, ids)
		}
		slices.Reverse(ids) // to go back
	}
	for _, id := range []string{"p", "gone"} {
		if c, ok := phrases.Step(bag, id, 1); ok {
			t.Errorf("from %q: got %q", id, c.ID)
		}
	}
}

func TestResolveMiniDriver(t *testing.T) {
	mini := phrases.Club{ID: "m", Type: driver, Name: "Mini Driver"}
	wood := phrases.Club{ID: "3w", Type: "Wood3", Name: "3 Wood"}
	bag := []phrases.Club{mini, {ID: "m3", Type: "Wood3", Name: "BRNR Mini"}, helpers.Bag()[0], wood}
	b := phrases.New("jupiter", nil, bag, anyWord)
	for phrase, want := range map[string]string{"driver": "d", "mini driver": "m", "three wood": "3w"} {
		cmd, _ := b.Command(phrase)
		if c, _ := cmd.Resolve(bag); c.ID != want {
			t.Errorf("%s: got %q, want %q", phrase, c.ID, want)
		}
	}
	cmd, _ := b.Command("driver")
	if c, _ := cmd.Resolve([]phrases.Club{mini, wood}); c.ID != "m" {
		t.Errorf("with only a mini driver: got %q", c.ID)
	}
}

func TestSayFor(t *testing.T) {
	b := phrases.New("jupiter", nil, helpers.Bag(), anyWord)
	for _, c := range helpers.Bag() {
		want := map[string]string{
			"d": "driver", "4w": "four wood", "gw": "gap wedge", "52": "fifty two", "56": "fifty six",
		}[c.ID]
		if got := b.SayFor(c, helpers.Bag()); got == "" || want != "" && got != want {
			t.Errorf("%s: %q", c.Name, got)
		}
	}
}

// TestSameEveryTime matters because the order of the grammar can change what is recognized.
func TestSameEveryTime(t *testing.T) {
	first := phrases.New("jupiter", phrases.DefaultKeys(), helpers.Bag(), anyWord).Grammar
	for range 20 {
		if again := phrases.New("jupiter", phrases.DefaultKeys(), helpers.Bag(), anyWord).Grammar; again != first {
			t.Fatal("the grammar came out in a different order")
		}
	}
}

func TestUnknownWordsAreDropped(t *testing.T) {
	b := phrases.New("jupiter", nil, nil, func(w string) bool { return w != "putter" })
	if _, ok := b.Command("putter"); ok || !slices.Contains(b.Dropped, "putter") {
		t.Errorf("kept a phrase the model does not know; dropped %q", b.Dropped)
	}
	if strings.Contains(b.Grammar, "putter") {
		t.Error("the grammar has a word the model does not know")
	}
}

func TestSureness(t *testing.T) {
	said := helpers.Words("aim a left")
	said[0].Conf, said[1].Conf = 0.7, 0.1 // small words do not count
	if got := phrases.Sureness(said); got != 0.7 {
		t.Errorf("got %v, want 0.7", got)
	}
}

func TestIsTalk(t *testing.T) {
	for text, want := range map[string]bool{
		"did you see that seven iron": true, "[unk] nice driver": true, "you should take more club there": true,
		"you need more club": true,
		"more club":          false, "seven iron": false, "": false,
	} {
		if got := phrases.IsTalk(helpers.Words(text)); got != want {
			t.Errorf("%q: got %v, want %v", text, got, want)
		}
	}
}

func TestSentence(t *testing.T) {
	for text, want := range map[string]string{
		"": "", "no such command": "No such command", "“driver” is already a command": "“driver” is already a command",
		"élan": "Élan",
	} {
		if got := phrases.Sentence(text); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}
