// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

const (
	sayMulligan, mulliganKey = "jupiter mulligan", "ctrl+m"
	doWake, doCarry          = "wake", "carry"
	doRun                    = "run"
	doPureplay               = "pureplay"
	doMic                    = "mic"
	wake, saySevenIron       = "jupiter", "jupiter seven iron"
	driver, sevenIron        = "Driver", "7 Iron"
)

func newTestApp(t *testing.T) (a *App, pressed chan string) {
	t.Helper()
	pressed = make(chan string, 10)
	a, err := New(&Options{
		SettingsPath: filepath.Join(t.TempDir(), "config.json"),
		Press:        func(key string) error { pressed <- key; return nil },
		Tone:         func(string, bool) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	a.cfg.Wake = wake
	a.rebuild()
	a.known = func(w string) bool { return w != "zorblax" }
	return a, pressed
}

func words(text string) []phrases.Word {
	fields := strings.Fields(text)
	out := make([]phrases.Word, len(fields))
	for i, w := range fields {
		out[i] = phrases.Word{Text: w, Conf: 1, Start: float64(i), End: float64(i) + 0.3}
	}
	return out
}

func (a *App) say(text string) { a.update(func() { a.heard(words(text), time.Now()) }) }

func (a *App) last() Entry {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.history) == 0 {
		return Entry{}
	}
	return *a.history[0]
}

// view is what the page would show.
func (a *App) view() *State {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.state()
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("never happened: %s", what)
}

func TestTalkIsIgnored(t *testing.T) {
	a, pressed := newTestApp(t)
	a.say("i hit the seven iron")
	a.say("mulligan")
	if a.last().Said != "" || len(pressed) != 0 {
		t.Fatalf("acted without the wake word: %+v", a.last())
	}
	a.say("jupiter did you see that seven iron")
	a.say("jupiter are you using my driver")
	a.say("jupiter do you want to jupiter mulligan")
	a.say(wake)
	a.update(func() { a.followBy = time.Time{} })
	if a.last().Said != "" {
		t.Fatalf("answered talk: %+v", a.last())
	}
	a.say(wake) // and then a pause
	a.say("mulligan")
	if got := <-pressed; got != mulliganKey {
		t.Fatal(got)
	}
	a.say("heat map")
	if len(pressed) != 0 {
		t.Fatal("the wake word only covers one command")
	}
	a.update(func() { a.heard(words(wake), time.Now().Add(-time.Minute)) })
	a.say("mulligan")
	if len(pressed) != 0 {
		t.Fatal("the wake word was too long ago")
	}
}

func TestUnsureAndPaused(t *testing.T) {
	a, pressed := newTestApp(t)
	w := words(sayMulligan)
	w[1].Conf = 0.4
	a.update(func() { a.heard(w, time.Now()) })
	if a.last().State != stateFailed || len(pressed) != 0 {
		t.Fatalf("%+v", a.last())
	}
	a.say("jupiter go to sleep")
	a.say(sayMulligan)
	if len(pressed) != 0 {
		t.Fatal("acted while asleep")
	}
	a.say("jupiter wake up")
	a.say(sayMulligan)
	if <-pressed != mulliganKey {
		t.Fatal("did not wake up")
	}
}

func TestNotACommand(t *testing.T) {
	a, _ := newTestApp(t)
	a.say("jupiter seven [unk] driver")
	if e := a.last(); e.State != stateFailed || e.Said != "seven … driver" ||
		e.Result != "That is not a command I know." {
		t.Errorf("%+v", e)
	}
}

func TestKeyPressFails(t *testing.T) {
	a, _ := newTestApp(t)
	a.opts.Press = func(string) error { return errors.New("click on Pureplay once") }
	a.say(sayMulligan)
	until(t, "told about it", func() bool { return a.last().State == stateFailed })
	if got := a.last().Result; got != "Click on Pureplay once" {
		t.Error(got)
	}
}

func TestSettings(t *testing.T) {
	a, _ := newTestApp(t)
	bad := func(x action, part string) {
		t.Helper()
		if err := a.act(&x); err == nil || !strings.Contains(err.Error(), part) {
			t.Errorf("%+v: got %v", x, err)
		}
	}
	bad(action{Do: doWake, Name: "Zorblax"}, "does not know")
	bad(action{Do: doWake, Name: "driver"}, "already a command")
	bad(action{Do: doWake, Name: " "}, "between one")
	bad(action{Do: doRun, Name: "dance"}, "no such command")
	bad(action{Do: "dance"}, "unknown action")
	newKey := func(key string, said ...string) action {
		return action{Do: "key.save", Index: -1, Phrases: said, Key: key}
	}
	bad(newKey("ctrl", "tee up"), "one key")
	bad(newKey("banana", "tee up"), "do not know")
	bad(newKey("p", "heat map"), "already presses Y")
	bad(newKey("p", "seven iron"), "built-in")
	bad(newKey("p", " "), "type what you want")

	slopes := newKey("Ctrl + P", "Show the Slopes", "")
	for _, x := range []*action{{Do: doWake, Name: " Rocket!"}, &slopes, {Do: doSounds}, {Do: "mic", Name: "USB"}} {
		if err := a.act(x); err != nil {
			t.Fatal(err)
		}
	}
	again, err := New(&a.opts)
	if err != nil {
		t.Fatal(err)
	}
	s := again.view()
	k := s.Keys[len(s.Keys)-1]
	if s.Wake != "rocket" || k.Name != "Ctrl+P" || s.Sounds || s.MicCfg.Name != "USB" {
		t.Errorf("%+v", s)
	}
	if cmd, _ := again.book.Command("show the slopes"); cmd.Arg != "ctrl+p" {
		t.Errorf("%+v", cmd)
	}
}

func TestEditKeys(t *testing.T) {
	a, _ := newTestApp(t)
	count := len(a.cfg.Keys)
	// Keeping one of its own phrases is not a clash.
	x := action{Do: "key.save", Index: 0, Phrases: []string{"mulligan"}, Key: "k"}
	if err := a.act(&x); err != nil || len(a.cfg.Keys) != count || a.cfg.Keys[0].Key != "k" {
		t.Fatalf("%v, %+v", err, a.cfg.Keys)
	}
	if err := a.act(&action{Do: "key.delete", Index: 0}); err != nil || len(a.cfg.Keys) != count-1 {
		t.Fatalf("%v, %+v", err, a.cfg.Keys)
	}
	if _, ok := a.book.Command("mulligan"); ok {
		t.Error("still knows a deleted command")
	}
	if err := a.act(&action{Do: "key.defaults"}); err != nil || a.cfg.Keys[0].Key != mulliganKey {
		t.Errorf("%v, %+v", err, a.cfg.Keys)
	}
}

func TestCarry(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.act(&action{Do: doCarry, Name: "7", Yards: 900}); err == nil {
		t.Error("accepted 900 yards")
	}
	if err := a.act(&action{Do: doCarry, Name: "7", Yards: 140}); err != nil {
		t.Fatal(err)
	}
	if again, err := New(&a.opts); err != nil || again.cfg.Carry["7"] != 140 {
		t.Fatalf("%v", err)
	}
	if err := a.act(&action{Do: doCarry, Name: "7"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.cfg.Carry["7"]; ok {
		t.Error("emptying it did not clear it")
	}
}

func TestWithoutPureplay(t *testing.T) {
	a, _ := newTestApp(t)
	a.say(saySevenIron)
	if e := a.last(); e.Label != sevenIron || !strings.Contains(e.Result, "not connected") {
		t.Fatalf("%+v", e)
	}
}

func TestRunFromThePage(t *testing.T) {
	a, pressed := newTestApp(t)
	if err := a.act(&action{Do: "pause", On: true}); err != nil {
		t.Fatal(err)
	}
	if err := a.act(&action{Do: doRun, Name: "mulligan"}); err != nil {
		t.Fatal(err)
	}
	if got := <-pressed; got != mulliganKey { // a click works even while not listening
		t.Error(got)
	}
}

func TestMicStatus(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := newTestApp(t)
		is := func(want string) {
			t.Helper()
			if got := a.view().Mic.Text; got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		}
		hear := func(level float32) {
			t.Helper()
			samples := make([]float32, 800)
			for i := range samples {
				samples[i] = level
			}
			if err := a.hear("browser 1", 16000, samples, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		is("Off")
		hear(0.1)
		is("Listening")
		if a.view().Level == 0 {
			t.Error("the bars did not move")
		}
		time.Sleep(silentAfter + time.Second)
		hear(0)
		is("On, but completely silent")
		time.Sleep(micTimeout + time.Second)
		a.tick(time.Now())
		is("Off")
	})
}

func TestHear(t *testing.T) {
	a, _ := newTestApp(t)
	const rate = 8000
	for i := range 20 {
		if err := a.hear("browser 1", rate, make([]float32, rate+i), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 20 {
		if got := <-a.audioIn; got.source != "browser 1" || got.rate != rate || len(got.samples) != rate+i {
			t.Errorf("passed on %d samples from %q at %d", len(got.samples), got.source, got.rate)
		}
	}
	if err := a.hear("browser 1", 1, nil, time.Now()); err == nil {
		t.Error("accepted a rate of 1")
	}
}

// TestSpeechStarts runs the real engine on silence. TestVoices is the one that talks to it.
func TestSpeechStarts(t *testing.T) {
	loadModel(t) // unpacks it, away from the other tests' folder
	home, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(home) // starting the engine changes folder, and this puts it back
	a, _ := newTestApp(t)
	a.known = nil
	installer := &fakeInstaller{}
	a.opts.Installer = installer
	a.opts.CacheDir = filepath.Join(os.TempDir(), "simcaddie-test")
	if err := a.act(
		&action{Do: doWake, Name: "rocket"},
	); err == nil ||
		!strings.Contains(err.Error(), "still starting") {
		t.Errorf("got %v", err)
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { a.runSpeech(ctx); close(done) }()
	defer func() { stop(); <-done }()
	until(t, "ready", func() bool { return a.view().Speech.OK })
	until(t, "deleted the version before the update", func() bool {
		installer.mu.Lock()
		defer installer.mu.Unlock()
		return len(installer.did) == 1 && installer.did[0] == deleteBackup
	})
	for range 20 {
		if err := a.hear("browser 1", 16000, make([]float32, 800), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	until(t, "listened", func() bool { return len(a.audioIn) == 0 })
	if err := a.act(&action{Do: doWake, Name: "zorblax"}); err == nil {
		t.Error("took a word that the model does not have")
	}
	if s := a.view(); !s.Speech.OK || len(s.History) != 0 {
		t.Errorf("%+v", s)
	}
}
