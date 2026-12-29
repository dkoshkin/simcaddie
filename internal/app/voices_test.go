// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dkoshkin/simcaddie/internal/config"
	"github.com/dkoshkin/simcaddie/internal/phrases"
	"github.com/dkoshkin/simcaddie/internal/speech"
	"github.com/dkoshkin/simcaddie/test/helpers"
)

var testModel = sync.OnceValues(func() (*speech.Model, error) {
	home, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.Chdir(home) }() // starting the engine changes folder
	return speech.Start(filepath.Join(os.TempDir(), "simcaddie-test"))
})

func loadModel(t *testing.T) *speech.Model {
	t.Helper()
	m, err := testModel()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// garage adds a hard room's echo and steady noise.
func garage(x []int16, rate int, seed uint64) []int16 {
	//nolint:gosec // The noise has to be the same on every run.
	r := rand.New(rand.NewPCG(seed, 7))
	tail := make([]float64, rate*4/10)
	for i := range tail {
		if i > rate/200 && r.Float64() < 0.02 {
			tail[i] = 0.35 * r.NormFloat64() * math.Exp(-float64(i)/float64(rate)*9)
		}
	}
	tail[0] = 1
	y := make([]float64, len(x))
	peak := 1.0
	for i := range y {
		for d, g := range tail[:min(len(tail), i+1)] {
			if g != 0 {
				y[i] += g * float64(x[i-d])
			}
		}
		peak = max(peak, math.Abs(y[i]))
	}
	out := make([]int16, len(x))
	for i := range y {
		out[i] = int16(y[i]/peak*9000 + r.NormFloat64()*180)
	}
	return out
}

// listen runs audio through the recognizer the way the app does.
func listen(t *testing.T, model *speech.Model, b *phrases.Phrasebook, rate int, x []int16) [][]phrases.Word {
	t.Helper()
	rec, err := model.NewRecognizer(rate, b.Grammar)
	if err != nil {
		t.Fatal(err)
	}
	defer rec.Close()
	x = slices.Concat(make([]int16, rate*3/10), x, make([]int16, rate*3/2)) // silence around it
	//nolint:gosec // The noise has to be the same on every run.
	r := rand.New(rand.NewPCG(1, 2))
	for i := range x {
		x[i] = int16(max(-32768, min(32767, float64(x[i])+r.NormFloat64()*20)))
	}
	var out [][]phrases.Word
	for len(x) > 0 {
		n := min(len(x), rate/20)
		if w := rec.Push(x[:n]); len(w) > 0 {
			out = append(out, w)
		}
		x = x[n:]
	}
	return out
}

// TestModelKnowsEveryWord matters because phrases with an unknown word are dropped, and only logged.
func TestModelKnowsEveryWord(t *testing.T) {
	model := loadModel(t)
	b := phrases.New(config.DefaultWake, phrases.DefaultKeys(), helpers.Bag(), model.Knows)
	if len(b.Dropped) > 0 {
		t.Errorf("the model does not know these: %q", b.Dropped)
	}
	if !model.Knows(config.DefaultWake) || model.Knows("zorblax") {
		t.Error("wrong about which words the model has")
	}
}

const fiftyTwo, pitchingWedge, fourHybrid = "52°", "Pitching Wedge", "4 Hybrid"

// polite has commands with words in front of them, and what they mean.
var polite = []struct{ say, want string }{
	{"give me the seven iron", sevenIron},
	{"show me the heat map", "Heat map"},
	{"take a mulligan", "Mulligan"},
	{"hit the driver", driver},
	{"switch to the fifty two degree", fiftyTwo},
	{"switch to driver", driver},
	{"switch to seven iron", sevenIron},
	{"switch to pitching wedge", pitchingWedge},
	{"switch to four hybrid", fourHybrid},
	{"use seven iron", sevenIron},
	{"using seven iron", sevenIron},
	{"use driver", driver},
	{"using the driver", driver},
	{"use fifty two", fiftyTwo},
	{"using pitching wedge", pitchingWedge},
	{"use nine iron", nineIron},
	{"using four hybrid", fourHybrid},
}

type score struct{ right, missed, wrong int }

// voiceTest is one synthetic voice trying everything.
type voiceTest struct {
	flite, dir, wake, voice string

	model  *speech.Model
	book   *phrases.Phrasebook
	scores map[string]*score
}

// TestVoices needs FLITE set to the flite program, a small speech synthesizer:
// https://github.com/festvox/flite
// It only reports scores, so read what it prints. WAKE tries another wake word.
//
// The voices take turns on purpose. The engine adds a little random noise from one sequence, so
// the scores only come out the same on every run when everything happens in the same order.
func TestVoices(t *testing.T) {
	flite := os.Getenv("FLITE")
	if flite == "" {
		t.Skip("set FLITE to run it")
	}
	model := loadModel(t)
	wake := os.Getenv("WAKE")
	if wake == "" {
		wake = config.DefaultWake
	}
	book := phrases.New(wake, phrases.DefaultKeys(), helpers.Bag(), model.Knows)
	t.Logf("dropped: %q; %d commands", book.Dropped, len(book.Phrases()))
	dir := filepath.Join(os.TempDir(), "simcaddie-wavs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	voices := []string{"slt", "rms", "awb", "kal16"}
	for _, voice := range voices {
		t.Run(voice, func(t *testing.T) {
			v := &voiceTest{
				flite: flite, dir: dir, wake: wake, voice: voice, model: model, book: book, scores: map[string]*score{},
			}
			v.run(t)
		})
	}
	// Last, so that the scores above stay the same.
	for _, voice := range voices {
		t.Run(voice+"-repeat", func(t *testing.T) {
			v := &voiceTest{
				flite: flite, dir: dir, wake: wake, voice: voice, model: model, book: book, scores: map[string]*score{},
			}
			v.runRepeat(t)
		})
	}
}

// runRepeat leaves out the wake word, as if one of these commands was just said.
func (v *voiceTest) runRepeat(t *testing.T) {
	t.Helper()
	for i, p := range v.book.Phrases() {
		cmd, _ := v.book.Command(p)
		if !cmd.Do.CanRepeat() || cmd.Do == phrases.NudgeAim && i%7 != 0 && isAmount(p) {
			continue
		}
		rate, x := v.say(t, p)
		v.check(t, repeatKind, p, x, rate, cmd.Label)
		v.check(t, repeatKind+"-garage", p, garage(x, rate, uint64(i)), rate, cmd.Label)
	}
	for i, p := range strings.Split(strings.TrimSpace(chatter+repeatChatter), "\n") {
		if strings.HasPrefix(p, config.DefaultWake+" ") {
			continue // that closes it
		}
		rate, x := v.say(t, p)
		v.check(t, repeatKind+"-chatter", p, x, rate, "")
		v.check(t, repeatKind+"-chatter-garage", p, garage(x, rate, uint64(i)), rate, "")
	}
	v.report(t, repeatKind, repeatKind+"-garage", repeatKind+"-chatter", repeatKind+"-chatter-garage")
}

func (v *voiceTest) report(t *testing.T, kinds ...string) {
	t.Helper()
	for _, kind := range kinds {
		s := v.scores[kind]
		t.Logf("%-28s right %3d  missed %2d  WRONG %2d", kind+"/"+v.voice, s.right, s.missed, s.wrong)
	}
}

func (v *voiceTest) run(t *testing.T) {
	t.Helper()
	for i, p := range v.book.Phrases() {
		cmd, _ := v.book.Command(p)
		if cmd.Do == phrases.NudgeAim && i%7 != 0 && isAmount(p) {
			continue
		}
		rate, x := v.say(t, v.wake+" "+p)
		v.check(t, "clean", p, x, rate, cmd.Label)
		v.check(t, "garage", p, garage(x, rate, uint64(i)), rate, cmd.Label)
	}
	for _, p := range polite {
		rate, x := v.say(t, v.wake+" "+p.say)
		v.check(t, "polite", p.say, x, rate, p.want)
	}
	for i, p := range strings.Split(strings.TrimSpace(chatter), "\n") {
		rate, x := v.say(t, p)
		v.check(t, "chatter", p, x, rate, "")
		v.check(t, "chatter-garage", p, garage(x, rate, uint64(i)), rate, "")
	}
	v.report(t, "clean", "garage", "polite", "chatter", "chatter-garage")
}

// isAmount is for the many aim commands with a number, of which only some are tried.
func isAmount(phrase string) bool {
	for _, part := range []string{"left ", "right ", "yard", "f"} {
		if strings.Contains(phrase, part) {
			return true
		}
	}
	return false
}

// say speaks some text, or reads it back from an earlier run.
func (v *voiceTest) say(t *testing.T, text string) (rate int, samples []int16) {
	t.Helper()
	path := filepath.Join(v.dir, fmt.Sprintf("%s-%s.wav", v.voice, strings.ReplaceAll(text, " ", "_")))
	if _, err := os.Stat(path); err != nil {
		//nolint:gosec // The person running the test chooses the program.
		out, err := exec.Command(v.flite, "-voice", v.voice, "-t", text, "-o", path).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	return helpers.ReadWAV(t, path)
}

// check scores what the app does with some audio.
func (v *voiceTest) check(t *testing.T, kind, text string, x []int16, rate int, want string) {
	t.Helper()
	s := v.scores[kind]
	if s == nil {
		s = &score{}
		v.scores[kind] = s
	}
	a := &App{
		opts: Options{Press: func(string) error { return nil }}, cfg: config.Config{Wake: v.wake}, book: v.book,
		watchers: make(chan struct{}),
	}
	raw := listen(t, v.model, v.book, rate, x)
	now := time.Now()
	if strings.HasPrefix(kind, repeatKind) {
		a.game.link = linkConnected
		a.startRepeat(now)
	}
	for _, words := range raw {
		ended := time.Duration(words[len(words)-1].End*1000) * time.Millisecond
		a.update(func() { a.heard(words, now.Add(ended)) })
	}
	got := ""
	for _, e := range a.view().History {
		if !strings.Contains(e.Result, "not clear") && !strings.Contains(e.Result, "not a command") {
			got = e.Label
		}
	}
	switch got {
	case want:
		s.right++
	case "":
		s.missed++
		t.Logf("  missed %s/%s %q: %v", kind, v.voice, text, raw)
	default:
		s.wrong++
		t.Logf("  WRONG %s/%s %q: got %q %v", kind, v.voice, text, got, raw)
	}
}

const repeatKind = "repeat"

// repeatChatter is talk about the commands that can be repeated.
const repeatChatter = `
you need more club
you need less club there
i always aim left
move right a bit
i think it needed more club
should i aim right of the bunker
it moved left at the end
can you move left a little i cannot see
that was less club than last time
just aim at the flag
`

const chatter = `
hey did you see that seven iron
hey nice driver that went a long way
hey do you want to take a mulligan
hey are you ready to go
hey what did you hit there was it the nine iron
hey nice shot with the pitching wedge
hey can you grab my putter
hey did you use the seven iron or the eight iron
hey are you using my driver
hey the heat map is on again
that was a really good shot with the seven iron
i think i should have hit the nine iron there
do you want another beer or are you good
we should probably take a mulligan on that one
how far is it to the front of the green
my driver has been awful today but the putter is working
did you see the game last night it went to overtime
you can hit the five iron and just lay up short of the water
what time do you need to be home for dinner
okay i am going to try the sand wedge from here
the kids are asleep so keep it down a little
that heat map thing is pretty cool
nice putt that broke way more than i expected
fifty two degrees outside and it is still raining
aim a little left the wind is coming off the right side
hey you should take more club there
hey you need more club into this wind
hey i had way less club than that
that was not enough you need more club
`
