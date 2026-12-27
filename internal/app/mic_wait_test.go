// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dkoshkin/simcaddie/internal/pureplay"
)

const doTestMic = "mic.test"

// micTester runs an app with a fakeMic, on a fake clock.
type micTester struct {
	*testing.T
	app     *App
	mic     *fakeMic
	pressed chan string
}

func testMic(t *testing.T, test func(m *micTester)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		a, pressed := newTestApp(t)
		mic := &fakeMic{sound: 0.1}
		a.opts.Mic = mic
		ctx, stop := context.WithCancel(t.Context())
		var running sync.WaitGroup
		running.Go(func() { a.runMic(ctx) })
		running.Go(func() {
			for ctx.Err() == nil {
				a.tick(time.Now())
				time.Sleep(tickEvery)
			}
		})
		defer func() { stop(); running.Wait() }()
		test(&micTester{T: t, app: a, mic: mic, pressed: pressed})
	})
}

// is checks the microphones that are open now, how often one was opened, and the status.
func (m *micTester) is(open string, times int, status string) {
	m.Helper()
	time.Sleep(time.Second)
	m.mic.mu.Lock()
	defer m.mic.mu.Unlock()
	if got := strings.Join(m.mic.open, " and "); got != open || len(m.mic.opened) != times {
		m.Fatalf("open: %q, after opening %q, want %q and %d times", got, m.mic.opened, open, times)
	}
	s := m.app.view()
	if s.Mic.Text != status || (s.Level > 0) != (open != "") || s.MicWaiting != (status == micWaiting) {
		m.Fatalf("got %+v, level %d, waiting %v, want %q", s.Mic, s.Level, s.MicWaiting, status)
	}
}

func (m *micTester) do(x *action) {
	m.Helper()
	if err := m.app.act(x); err != nil {
		m.Fatal(err)
	}
}

const (
	defaultMic = "default" // what fakeMic calls it in open
	listening  = "Listening"
)

func TestMicWaitsForPureplay(t *testing.T) {
	testMic(t, func(m *micTester) {
		m.is("", 0, micWaiting)
		time.Sleep(time.Hour)
		m.is("", 0, micWaiting)
		m.app.handler.Connected("token", true)
		m.is(defaultMic, 1, listening)
	})
}

func TestMicNeedsApproval(t *testing.T) {
	testMic(t, func(m *micTester) {
		m.app.handler.Approving()
		m.is("", 0, micWaiting)
		m.app.handler.Disconnected(pureplay.Disconnect{Refused: true})
		m.is("", 0, micWaiting)
		m.app.handler.Connected("token", false) // read only
		m.is(defaultMic, 1, listening)
	})
}

func TestMicClosesWithPureplay(t *testing.T) {
	testMic(t, func(m *micTester) {
		m.app.handler.Connected("token", true)
		m.is(defaultMic, 1, listening)
		m.app.handler.Disconnected(pureplay.Disconnect{})
		if s := m.app.view(); s.Mic.Text != micWaiting || s.Level != 0 {
			t.Errorf("not at once: %+v, level %d", s.Mic, s.Level)
		}
		m.is("", 1, micWaiting)
		m.app.handler.Connected("token", true)
		m.is(defaultMic, 2, listening)

		m.do(&action{Do: doPureplay, Name: elsewhere})
		m.is("", 2, micWaiting)
		m.app.handler.Connected("token", true)
		m.is(defaultMic, 3, listening)

		m.app.handler.Disconnected(pureplay.Disconnect{})
		m.mic.setBroken(errors.New(unplugged))
		m.app.handler.Connected("token", true)
		time.Sleep(time.Second)
		if got := m.app.view().Mic.Text; got != unplugged {
			t.Errorf("got %q", got)
		}
		m.app.handler.Disconnected(pureplay.Disconnect{})
		time.Sleep(time.Second)
		if got := m.app.view().Mic.Text; got != micWaiting {
			t.Errorf("still shows %q", got)
		}
	})
}

func TestPausedKeepsMicOpen(t *testing.T) {
	testMic(t, func(m *micTester) {
		m.app.handler.Connected("token", true)
		m.is(defaultMic, 1, listening)
		m.app.say("jupiter go to sleep")
		m.is(defaultMic, 1, listening)
		m.app.say("jupiter wake up")
		if m.app.Paused() {
			t.Error("did not wake up")
		}
		m.is(defaultMic, 1, listening)
	})
}

func TestNoCommandsWithoutPureplay(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	a, pressed := newTestApp(t)
	a.opts.Mic = &fakeMic{}
	sounds := 0
	a.opts.Tone = func(string, bool) { sounds++ }
	try := func() {
		t.Helper()
		for _, said := range []string{sayMulligan, saySevenIron, "jupiter seven zorblax driver", wake} {
			a.say(said)
		}
		if s := a.view(); len(s.History) != 0 || s.FollowUp || len(pressed) != 0 || sounds != 0 || logged.Len() != 0 {
			t.Fatalf("history %+v, follow up %v, %d sounds, log %q", s.History, s.FollowUp, sounds, logged.String())
		}
	}
	try()
	if err := a.act(&action{Do: doTestMic, On: true}); err != nil {
		t.Fatal(err)
	}
	try()
	a.handler.Connected("token", false)
	a.say(sayMulligan)
	if got := <-pressed; got != mulliganKey {
		t.Error(got)
	}
}

func TestMicTest(t *testing.T) {
	testMic(t, func(m *micTester) {
		m.do(&action{Do: doTestMic, On: true})
		m.is(defaultMic, 1, listening)
		if !m.app.view().MicTest {
			t.Error("the page does not know")
		}
		time.Sleep(micTest - 3*time.Second)
		m.is(defaultMic, 1, listening)
		time.Sleep(2 * time.Second)
		m.is("", 1, micWaiting)
		if m.app.view().MicTest {
			t.Error("the page still shows it")
		}

		m.do(&action{Do: doTestMic, On: true})
		m.is(defaultMic, 2, listening)
		m.do(&action{Do: doTestMic})
		m.is("", 2, micWaiting)

		m.do(&action{Do: doMic, On: true}) // the page's
		if err := m.app.act(&action{Do: doTestMic, On: true}); err == nil {
			t.Error("tested the page's microphone")
		}
	})
}

func TestConnectDuringMicTest(t *testing.T) {
	testMic(t, func(m *micTester) {
		m.do(&action{Do: doTestMic, On: true})
		m.is(defaultMic, 1, listening)
		m.app.handler.Connected("token", true)
		if m.app.view().MicTest {
			t.Error("the test went on")
		}
		time.Sleep(2 * micTest)
		m.is(defaultMic, 1, listening) // without closing in between
		m.app.say(sayMulligan)
		if got := <-m.pressed; got != mulliganKey {
			t.Error(got)
		}
		m.app.handler.Disconnected(pureplay.Disconnect{})
		m.is("", 1, micWaiting)
	})
}

func TestChangeMicDuringTest(t *testing.T) {
	testMic(t, func(m *micTester) {
		m.do(&action{Do: doTestMic, On: true})
		time.Sleep(20 * time.Second)
		m.do(&action{Do: doMic, Name: headset})
		m.is(headset, 2, listening)
		time.Sleep(10 * time.Second)
		m.is("", 2, micWaiting)
	})
}

func TestBrowserMicWithoutPureplay(t *testing.T) {
	testMic(t, func(m *micTester) {
		m.do(&action{Do: doTestMic, On: true})
		m.is(defaultMic, 1, listening)
		m.do(&action{Do: doMic, On: true})
		m.is("", 1, "Off")
		if m.app.view().MicTest {
			t.Error("the test went on")
		}
		m.app.say(sayMulligan)
		if got := <-m.pressed; got != mulliganKey {
			t.Error(got)
		}
		m.app.handler.Connected("token", true)
		m.is("", 1, "Off")
	})
}

// TestMicFailsWhileClosing has a microphone that is unplugged just as another one is chosen.
func TestMicFailsWhileClosing(t *testing.T) {
	testMic(t, func(m *micTester) {
		m.mic.ending = errors.New(unplugged)
		m.app.handler.Connected("token", true)
		m.is(defaultMic, 1, listening)
		m.do(&action{Do: doMic, On: true})
		m.is("", 1, "Off")
	})
}

// TestHalfASentence checks that the recognizer starts over, so that what was said before the
// microphone or its purpose changed is not joined to what is said after it.
func TestHalfASentence(t *testing.T) {
	a, _ := newTestApp(t)
	a.opts.Mic = &fakeMic{}
	do := func(x *action) {
		t.Helper()
		if err := a.act(x); err != nil {
			t.Fatal(err)
		}
	}
	for _, step := range []struct {
		name   string
		change func()
	}{
		{"start", func() {}},
		{"test", func() { do(&action{Do: doTestMic, On: true}) }},
		{"connect during the test", func() { a.handler.Connected("token", true) }},
		{"another microphone", func() { do(&action{Do: doMic, Name: headset}) }},
		{"the page's microphone", func() { do(&action{Do: doMic, On: true}) }},
		{"back again", func() { do(&action{Do: doMic}) }},
		{"disconnect", func() { a.handler.Disconnected(pureplay.Disconnect{}) }},
	} {
		step.change()
		select {
		case <-a.newBook:
		default:
			t.Errorf("%s: the recognizer goes on with the old sentence", step.name)
		}
	}
}
