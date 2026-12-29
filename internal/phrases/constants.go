// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package phrases

import (
	"regexp"
	"strings"
)

// Action is what a command does.
type Action string

// The actions a phrase can ask for.
const (
	SelectClub  Action = "club"    // Arg is a club type
	SelectLoft  Action = "loft"    // uses Loft
	SelectNamed Action = "named"   // Arg is a club's name in the bag
	SelectID    Action = "id"      // Arg is a club's ID in the bag; no phrase has it
	LongerClub  Action = "longer"  // the next longer club
	ShorterClub Action = "shorter" // the next shorter club
	SuggestClub Action = "suggest"
	NudgeAim    Action = "aim" // uses FeetRight and Unit
	ResetAim    Action = "aimReset"
	PressKey    Action = "key" // Arg is the key
	Sleep       Action = "sleep"
	Wake        Action = "wake"
)

// CanRepeat is whether players say it a few times in a row, so that it needs no wake word right after another
// one. A wrong one must be harmless.
func (do Action) CanRepeat() bool {
	return do == NudgeAim || do == ResetAim || do == LongerClub || do == ShorterClub
}

const (
	unknown = "[unk]" // what the recognizer returns for a word outside the grammar
	minWake = 0.6     // short wake words are easily imagined in other talk
)

// Pureplay turns the aim by an angle, but golfers think in yards at the target, so amounts
// are yards or feet sideways at the distance being aimed at.
const (
	aimNormal = 15 // feet, for "aim left"
	aimLittle = 6  // feet, for "aim a little left"
)

// aimUnit is how an amount to move the aim was said.
type aimUnit int

const (
	aimYards  aimUnit = iota // a number of yards
	aimFeet                  // a number of feet, so the answer is in feet too
	aimScaled                // no number, so it is less for a short shot
)

// aimAmounts are the numbers of yards or feet that can be said.
var aimAmounts = []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 15, 20, 30}

// Politeness people put in front of a command. The recognizer gets only these:
// with none it does not follow "give me the seven iron", and with many it mixes up more
// commands in an echoey room.
var clubLeads = []string{"give me the", "switch to", "use", "using"}

const (
	viewLead = "show me the"
	takeLead = "take a"
)

// leads are what is left of the words above, and of others it may hear,
// without the small words.
var leads = []string{"give", "show", "take", "switch to", "use", "using", "do", "to"}

// talk is how ordinary sentences start after "hey". Without these to choose from, the
// recognizer hears "hey, did you see that seven iron" as "hey, using seven iron".
var talk = []string{
	"did you see that",
	"did you",
	"do you want to",
	"are you",
	"you should",
	"you need more club", "you need less club",
	"nice",
	"that was",
	"what",
	"how",
	"can you",
	"look at that",
}

var (
	ones = strings.Fields("zero one two three four five six seven eight nine ten eleven twelve thirteen fourteen " +
		"fifteen sixteen seventeen eighteen nineteen")
	tens = strings.Fields("- - twenty thirty forty fifty sixty")
)

var (
	notWord = regexp.MustCompile(`[^a-z0-9']+`)
	number  = regexp.MustCompile(`\d+`)
	mini    = regexp.MustCompile(`(?i)\bmini`)
)
