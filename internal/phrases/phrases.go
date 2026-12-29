// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package phrases is what the app understands: the grammar for the recognizer, and what each phrase means.
package phrases

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Command is what a phrase asks the app to do.
type Command struct {
	Do        Action
	Arg       string  // club type, club name or key
	Loft      int     // of the wedge to select, in degrees
	FeetRight int     // how far to move the aim; negative is left
	Unit      aimUnit // of FeetRight, the way it was said
	Label     string  // what the page shows
}

// KeyCommand is a phrase that presses a Pureplay shortcut.
type KeyCommand struct {
	Phrases []string `json:"phrases"`
	Key     string   `json:"key"`
}

// DefaultKeys are the shortcuts a new player starts with. They are from Pureplay's "Keyboard shortcuts" help page.
func DefaultKeys() []KeyCommand {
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

func spell(n int) string {
	if n < 20 {
		return ones[n]
	}
	if n%10 == 0 {
		return tens[n/10]
	}
	return tens[n/10] + " " + ones[n%10]
}

// Phrasebook is everything the app understands, for one wake word and set of bags.
type Phrasebook struct {
	Wake    string
	Grammar string   // JSON list for Vosk
	Dropped []string // phrases with a word the model does not know

	commands map[string]Command
	bare     map[string]Command // the same without small words
}

// New makes a phrasebook. The player's own commands win over built-in phrases, and phrases with
// a word that is not known are dropped.
func New(wake string, keys []KeyCommand, bag []Club, known func(string) bool) *Phrasebook {
	b := &builder{
		book:  &Phrasebook{Wake: wake, commands: map[string]Command{}, bare: map[string]Command{}},
		known: known,
		lines: []string{wake, unknown},
	}
	b.addKeys(keys)
	b.addClubs(bag)
	b.add("suggested club", Command{Do: SuggestClub, Label: "Suggested club"})
	b.add("more club", Command{Do: LongerClub, Label: "More club"})
	b.add("less club", Command{Do: ShorterClub, Label: "Less club"})
	b.add("reset aim", Command{Do: ResetAim, Label: "Reset aim"})
	b.addAim("left", -1)
	b.addAim("right", 1)
	b.add("go to sleep", Command{Do: Sleep, Label: "Not listening"})
	b.add("wake up", Command{Do: Wake, Label: "Listening"})
	b.addTalk()
	return b.finish()
}

// Command finds a command by its exact phrase, without the wake word.
func (b *Phrasebook) Command(phrase string) (Command, bool) {
	cmd, ok := b.commands[phrase]
	return cmd, ok
}

// Phrases lists every command's phrase, sorted.
func (b *Phrasebook) Phrases() []string { return slices.Sorted(maps.Keys(b.commands)) }

// builder collects a phrasebook's commands and the grammar lines for them. The lines are always
// in the same order, so the recognizer behaves the same on every run.
type builder struct {
	book  *Phrasebook
	known func(string) bool
	lines []string
}

// add takes a phrase, with the words people may put in front of it.
func (b *builder) add(phrase string, cmd Command, lead ...string) {
	if !allKnown(phrase, b.known) {
		b.book.Dropped = append(b.book.Dropped, phrase)
		return
	}
	if _, taken := b.book.commands[phrase]; taken {
		return
	}
	b.book.commands[phrase] = cmd
	if bare := bareText(strings.Fields(phrase)); b.book.bare[bare] == (Command{}) {
		b.book.bare[bare] = cmd
	}
	b.lines = append(b.lines, phrase, b.book.Wake+" "+phrase)
	for _, l := range lead {
		b.lines = append(b.lines, l+" "+phrase, b.book.Wake+" "+l+" "+phrase)
	}
}

func (b *builder) addKeys(keys []KeyCommand) {
	for _, k := range keys {
		for _, p := range k.Phrases {
			lead := viewLead
			if p == "mulligan" {
				lead = takeLead
			}
			b.add(p, Command{Do: PressKey, Arg: k.Key, Label: Sentence(k.Phrases[0])}, lead)
		}
	}
}

func (b *builder) addClubs(bag []Club) {
	clubs := clubPhrases(bag)
	for _, p := range slices.Sorted(maps.Keys(clubs)) {
		b.add(p, clubs[p], clubLeads...)
	}
	for _, c := range bag {
		if p := Clean(c.Name); len(p) > 3 && !strings.ContainsAny(p, "0123456789") {
			b.add(p, Command{Do: SelectNamed, Arg: c.Name, Label: c.Name}, clubLeads...)
		}
	}
}

// addAim adds the aim commands for one side. The sign is -1 for left and 1 for right.
func (b *builder) addAim(side string, sign int) {
	for _, verb := range []string{"aim", "move"} {
		b.add(verb+" "+side, Command{
			Do: NudgeAim, FeetRight: sign * aimNormal, Unit: aimScaled, Label: "Aim " + side,
		})
		b.add(verb+" a little "+side, Command{
			Do: NudgeAim, FeetRight: sign * aimLittle, Unit: aimScaled, Label: "Aim a little " + side,
		})
		for _, n := range aimAmounts {
			b.addAimAmount(verb, side, sign, n)
		}
	}
}

// addAimAmount adds the ways to say one number of yards or feet. They are yards unless you say feet.
func (b *builder) addAimAmount(verb, side string, sign, n int) {
	inYards := Command{Do: NudgeAim, FeetRight: sign * n * 3, Unit: aimYards, Label: fmt.Sprintf("Aim %s %d", side, n)}
	inFeet := Command{Do: NudgeAim, FeetRight: sign * n, Unit: aimFeet, Label: fmt.Sprintf("Aim %s %d ft", side, n)}
	number, yards, feet := spell(n), "yards", "feet"
	if n == 1 {
		yards, feet = "yard", "foot"
	}
	b.add(phrase(verb, side, number), inYards)
	b.add(phrase(verb, side, number, yards), inYards)
	b.add(phrase(verb, side, number, feet), inFeet)
	b.add(phrase(verb, number, yards, side), inYards)
	b.add(phrase(verb, number, feet, side), inFeet)
}

func phrase(words ...string) string { return strings.Join(words, " ") }

func (b *builder) addTalk() {
	for _, t := range talk {
		if allKnown(t, b.known) {
			b.lines = append(b.lines, b.book.Wake+" "+t)
		}
	}
}

func (b *builder) finish() *Phrasebook {
	data, _ := json.Marshal(b.lines) // strings always encode
	b.book.Grammar = string(data)
	return b.book
}

func allKnown(phrase string, known func(string) bool) bool {
	words := strings.Fields(phrase)
	return len(words) > 0 && !slices.ContainsFunc(words, func(w string) bool { return !known(w) })
}

// Clean turns typed text into the lower-case words the recognizer uses.
func Clean(s string) string {
	return strings.TrimSpace(notWord.ReplaceAllString(strings.ToLower(s), " "))
}

// Sentence starts text with a capital letter.
func Sentence(s string) string {
	first, size := utf8.DecodeRuneInString(s) // it can be a “, which is more than one byte
	if size == 0 {
		return s
	}
	return string(unicode.ToUpper(first)) + s[size:]
}
