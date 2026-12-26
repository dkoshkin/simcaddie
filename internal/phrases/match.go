// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package phrases

import (
	"slices"
	"strings"
)

const (
	unknown = "[unk]" // what the recognizer returns for a word outside the grammar
	minWake = 0.6     // short wake words are easily imagined in other talk
)

// Word is one recognized word. Confidence goes from 0 to 1.
type Word struct {
	Text  string  `json:"word"`
	Conf  float64 `json:"conf"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// Unknown is whether the recognizer heard something it could not place.
func (w Word) Unknown() bool { return w.Text == unknown }

// IsTalk is whether what follows the wake word was not meant for the app.
func IsTalk(words []Word) bool {
	var text strings.Builder
	for _, w := range words {
		if !w.Unknown() {
			text.WriteString(w.Text + " ")
		}
	}
	for _, t := range talk {
		first := strings.Join(strings.Fields(t)[:min(2, len(strings.Fields(t)))], " ")
		if strings.HasPrefix(text.String(), first+" ") {
			return true
		}
	}
	return false
}

// leads are what is left of those, and of others it may hear, without the small words.
var leads = []string{"give", "show", "take", "switch to", "use", "using", "do", "to"}

// AfterWake returns what follows the last wake word, and whether there was one.
func (b *Phrasebook) AfterWake(words []Word) ([]Word, bool) {
	wake := strings.Fields(b.Wake)
	for i := len(words) - len(wake); i >= 0; i-- {
		match := true
		for j, w := range wake {
			match = match && words[i+j].Text == w && words[i+j].Conf >= minWake
		}
		if match {
			return words[i+len(wake):], true
		}
	}
	return nil, false
}

// Find looks up a command. The whole sentence has to be one, apart from politeness and
// noise around it, so talking about a club does not select it.
func (b *Phrasebook) Find(words []Word) (Command, bool) {
	var said []string
	for _, w := range words {
		if !w.Unknown() {
			said = append(said, w.Text)
		} else if len(said) > 0 && w.End-w.Start > 0.35 {
			return Command{}, false // other talk after the command
		}
	}
	text := bareText(said)
	if cmd, ok := b.bare[text]; ok {
		return cmd, true
	}
	for _, lead := range leads {
		if rest, ok := strings.CutPrefix(text, lead+" "); ok {
			if cmd, ok := b.bare[rest]; ok {
				return cmd, true
			}
		}
	}
	return Command{}, false
}

// smallWord is for words that carry no meaning here, and the recognizer adds or drops them easily.
func smallWord(w string) bool { return w == "a" || w == "the" || w == "me" || w == "my" }

func bareText(words []string) string {
	var kept []string
	for _, w := range words {
		if !smallWord(w) {
			kept = append(kept, w)
		}
	}
	return strings.Join(kept, " ")
}

// Sureness is that of the least sure word that matters.
func Sureness(words []Word) float64 {
	sure := 1.0
	for _, w := range words {
		if !w.Unknown() && !smallWord(w.Text) {
			sure = min(sure, w.Conf)
		}
	}
	return sure
}

// TrimNoise drops what the recognizer could not place at either end.
func TrimNoise(words []Word) []Word {
	for len(words) > 0 && words[0].Unknown() {
		words = words[1:]
	}
	if !slices.ContainsFunc(words, func(w Word) bool { return !w.Unknown() }) {
		return nil
	}
	return words
}
