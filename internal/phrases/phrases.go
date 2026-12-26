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

// Action is what a command does.
type Action string

// The actions a phrase can ask for.
const (
	SelectClub  Action = "club"  // Arg is a club type
	SelectLoft  Action = "loft"  // uses Loft
	SelectNamed Action = "named" // Arg is a club's name in the bag
	SuggestClub Action = "suggest"
	NudgeAim    Action = "aim" // uses FeetRight
	ResetAim    Action = "aimReset"
	PressKey    Action = "key" // Arg is the key
	Sleep       Action = "sleep"
	Wake        Action = "wake"
)

// Command is what a phrase asks the app to do.
type Command struct {
	Do        Action
	Arg       string // club type, club name, key, aimScaled or aimFeet
	Loft      int    // of the wedge to select, in degrees
	FeetRight int    // how far to move the aim; negative is left
	Label     string // what the page shows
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

var (
	ones = strings.Fields("zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen " +
		"fifteen sixteen seventeen eighteen nineteen")
	tens = strings.Fields("- - twenty thirty forty fifty sixty")
)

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
var talk = []string{
	"did you see that", "did you", "do you want to", "are you", "you should", "nice", "that was", "what", "how",
	"can you", "look at that",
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
func (b *Phrasebook) Phrases() []string { return sortedKeys(b.commands) }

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
	for _, p := range sortedKeys(clubs) {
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
		b.add(verb+" "+side, Command{Do: NudgeAim, FeetRight: sign * aimNormal, Arg: aimScaled, Label: "Aim " + side})
		b.add(verb+" a little "+side,
			Command{Do: NudgeAim, FeetRight: sign * aimLittle, Arg: aimScaled, Label: "Aim a little " + side})
		for _, n := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 15, 20, 30} {
			inYards := Command{Do: NudgeAim, FeetRight: sign * n * 3, Label: fmt.Sprintf("Aim %s %d", side, n)}
			inFeet := Command{
				Do:        NudgeAim,
				FeetRight: sign * n,
				Arg:       aimFeet,
				Label:     fmt.Sprintf("Aim %s %d ft", side, n),
			}
			yard, foot := "yards", "feet"
			if n == 1 {
				yard, foot = "yard", "foot"
			}
			b.add(verb+" "+side+" "+spell(n), inYards) // yards unless you say feet
			b.add(verb+" "+side+" "+spell(n)+" "+yard, inYards)
			b.add(verb+" "+side+" "+spell(n)+" "+foot, inFeet)
			b.add(verb+" "+spell(n)+" "+yard+" "+side, inYards)
			b.add(verb+" "+spell(n)+" "+foot+" "+side, inFeet)
		}
	}
}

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

// Clean turns typed text into the lower-case words the recognizer uses.
func Clean(s string) string {
	return strings.TrimSpace(notWord.ReplaceAllString(strings.ToLower(s), " "))
}

// Sentence starts text with a capital letter.
func Sentence(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
