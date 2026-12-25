// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package phrases

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Order is what a phrase means.
type Order struct {
	Do    string // club, loft, named, suggest, aim, aimReset, key, sleep, wake
	Arg   string // club type, club name, key, aimScaled or aimFeet
	N     int    // loft, or feet to aim right
	Label string // what the page shows
}

// KeyCommand is a phrase that presses a Pureplay shortcut.
type KeyCommand struct {
	Phrases []string `json:"phrases"`
	Key     string   `json:"key"`
}

// The keys are from Pureplay's "Keyboard shortcuts" help page.
func defaultKeys() []KeyCommand {
	return []KeyCommand{
		{[]string{"mulligan", "do over"}, "ctrl+m"},
		{[]string{"heat map"}, "y"},
		{[]string{"aim point", "green view"}, "f3"},
		{[]string{"green grid"}, "g"},
		{[]string{"contour lines"}, "e"},
		{[]string{"flyover"}, "o"},
		{[]string{"fly to the aim point"}, "j"},
		{[]string{"fly to the ball", "back to the ball"}, "6"},
		{[]string{"scorecard"}, "t"},
		{[]string{"first person"}, "f6"},
		{[]string{"ball trails"}, "f1"},
		{[]string{"skip player"}, "f7"},
	}
}

var ones = strings.Fields("zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen")
var tens = strings.Fields("- - twenty thirty forty fifty sixty")

func spell(n int) string {
	if n < 20 {
		return ones[n]
	}
	if n%10 == 0 {
		return tens[n/10]
	}
	return tens[n/10] + " " + ones[n%10]
}

// Politeness people put in front of a command. The recognizer gets only these:
// with none it does not follow "give me the seven iron", and with many it mixes up more
// commands in an echoey room.
var clubLeads = []string{"give me the", "switch to", "use", "using"}

const (
	viewLead = "show me the"
	takeLead = "take a"
)

// talk is how ordinary sentences start after "hey". Without these to choose from, the
// recognizer hears "hey, did you see that seven iron" as "hey, using seven iron".
var talk = []string{"did you see that", "did you", "do you want to", "are you", "you should", "nice", "that was", "what", "how", "can you", "look at that"}

// Phrasebook is everything the app understands, for one wake word and set of bags.
type Phrasebook struct {
	Wake    string
	orders  map[string]Order
	bare    map[string]Order // the same without small words
	Grammar string           // JSON list for Vosk
	Dropped []string         // phrases with a word the model does not know
}

func newPhrasebook(wake string, keys []KeyCommand, bag []Club, known func(string) bool) *Phrasebook {
	b := &Phrasebook{Wake: wake, orders: map[string]Order{}, bare: map[string]Order{}}
	lines := []string{wake, "[unk]"}
	add := func(phrase string, o Order, lead ...string) {
		if !allKnown(phrase, known) {
			b.Dropped = append(b.Dropped, phrase)
			return
		}
		if _, taken := b.orders[phrase]; taken {
			return
		}
		b.orders[phrase] = o
		if bare := bareText(strings.Fields(phrase)); b.bare[bare] == (Order{}) {
			b.bare[bare] = o
		}
		lines = append(lines, phrase, wake+" "+phrase)
		for _, l := range lead {
			lines = append(lines, l+" "+phrase, wake+" "+l+" "+phrase)
		}
	}
	// The player's own commands first, so they win over built-in phrases.
	for _, k := range keys {
		for _, p := range k.Phrases {
			lead := viewLead
			if p == "mulligan" {
				lead = takeLead
			}
			add(p, Order{Do: "key", Arg: k.Key, Label: sentence(k.Phrases[0])}, lead)
		}
	}
	clubs := clubPhrases(bag)
	for _, p := range sortedKeys(clubs) {
		add(p, clubs[p], clubLeads...)
	}
	for _, c := range bag {
		if p := clean(c.Name); len(p) > 3 && !strings.ContainsAny(p, "0123456789") {
			add(p, Order{Do: "named", Arg: c.Name, Label: c.Name}, clubLeads...)
		}
	}
	add("suggested club", Order{Do: "suggest", Label: "Suggested club"})
	add("reset aim", Order{Do: "aimReset", Label: "Reset aim"})
	for side, sign := range map[string]int{"left": -1, "right": 1} {
		for _, verb := range []string{"aim", "move"} {
			add(verb+" "+side, Order{Do: "aim", N: sign * aimNormal, Arg: aimScaled, Label: "Aim " + side})
			add(verb+" a little "+side, Order{Do: "aim", N: sign * aimLittle, Arg: aimScaled, Label: "Aim a little " + side})
			for _, n := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 15, 20, 30} {
				inYards := Order{Do: "aim", N: sign * n * 3, Label: fmt.Sprintf("Aim %s %d", side, n)}
				inFeet := Order{Do: "aim", N: sign * n, Arg: aimFeet, Label: fmt.Sprintf("Aim %s %d ft", side, n)}
				yard, foot := "yards", "feet"
				if n == 1 {
					yard, foot = "yard", "foot"
				}
				add(verb+" "+side+" "+spell(n), inYards) // yards unless you say feet
				add(verb+" "+side+" "+spell(n)+" "+yard, inYards)
				add(verb+" "+side+" "+spell(n)+" "+foot, inFeet)
				add(verb+" "+spell(n)+" "+yard+" "+side, inYards)
				add(verb+" "+spell(n)+" "+foot+" "+side, inFeet)
			}
		}
	}
	add("go to sleep", Order{Do: "sleep", Label: "Not listening"})
	add("wake up", Order{Do: "wake", Label: "Listening"})
	for _, t := range talk {
		if allKnown(t, known) {
			lines = append(lines, wake+" "+t)
		}
	}
	data, _ := json.Marshal(lines) // strings always encode
	b.Grammar = string(data)
	return b
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func allKnown(phrase string, known func(string) bool) bool {
	words := strings.Fields(phrase)
	return len(words) > 0 && !slices.ContainsFunc(words, func(w string) bool { return !known(w) })
}

var notWord = regexp.MustCompile(`[^a-z0-9']+`)

// clean turns typed text into the lower-case words the recognizer uses.
func clean(s string) string {
	return strings.TrimSpace(notWord.ReplaceAllString(strings.ToLower(s), " "))
}

func sentence(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
