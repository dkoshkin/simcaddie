// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

const (
	desk, deskUID       = "Desk", "uid-1"
	headset, headsetUID = "Headset", "uid-2"
)

// fakeMac has microphones that hear what a test puts in.
type fakeMac struct {
	mu      sync.Mutex
	allowed permission
	asked   int
	mics    []device
	usual   uint32 // the default microphone
	broken  error
	hear    func(samples []float32) // set while a microphone is open
	opened  []string
	isOpen  int // now
	awake   int
	app     bool
}

func newFakeMac() *fakeMac {
	return &fakeMac{allowed: allowed, mics: []device{{1, deskUID, desk}, {2, headsetUID, headset}}, usual: 1}
}

func (m *fakeMac) permission() permission { return m.allowed }
func (m *fakeMac) ask()                   { m.asked++ }
func (m *fakeMac) isApp() bool            { return m.app }

func (m *fakeMac) microphones() (mics []device, usual uint32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.mics), m.usual
}

func (m *fakeMac) open(uid string, hear func([]float32)) (shut func(), err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.broken != nil {
		return nil, m.broken
	}
	m.opened, m.hear = append(m.opened, uid), hear
	m.isOpen++
	return func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.hear = nil
		m.isOpen--
	}, nil
}

func (m *fakeMac) keepAwake() (letGo func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.awake++
	return func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.awake--
	}
}

// change is something that happens to the Mac while it listens.
func (m *fakeMac) change(f func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f()
}

// talk sends sound until ctx is done, whichever microphone is open.
func (m *fakeMac) talk(ctx context.Context) {
	for ctx.Err() == nil {
		m.mu.Lock()
		hear := m.hear
		m.mu.Unlock()
		if hear != nil {
			hear(make([]float32, 2400))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// is checks which microphones were opened so far, and whether the Mac is kept awake. That is only
// for as long as one is open.
func (m *fakeMac) is(t *testing.T, awake int, opened ...string) {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if !slices.Equal(m.opened, opened) || m.awake != awake {
		t.Errorf("opened %q and awake %d, want %q and %d", m.opened, m.awake, opened, awake)
	}
	if m.isOpen != awake {
		t.Errorf("%d microphones are open, want %d", m.isOpen, awake)
	}
}

func ignore(int, []float32) error { return nil }

func TestFindMic(t *testing.T) {
	mac := newFakeMac()
	for name, want := range map[string]string{"": deskUID, desk: deskUID, headset: headsetUID} {
		if got, err := findMic(mac, name); err != nil || got.uid != want {
			t.Errorf("%q: got %+v, %v, want %s", name, got, err, want)
		}
	}
	if _, err := findMic(mac, "USB"); err == nil || err.Error() != "USB is unplugged" {
		t.Errorf("got %v", err)
	}
	mac.mics, mac.usual = nil, 0
	if _, err := findMic(mac, ""); err == nil || err.Error() != "No microphone found" {
		t.Errorf("got %v", err)
	}
}

func TestMicPermission(t *testing.T) {
	const settings = " in System Settings > Privacy & Security > Microphone"
	for _, c := range []struct {
		answer permission
		app    bool
		want   string
	}{
		{notAnswered, true, "Allow the microphone when macOS asks"},
		{refused, true, "Allow the microphone for SimCaddie" + settings},
		{restricted, true, "Allow the microphone for SimCaddie" + settings},
		{refused, false, "Allow the microphone for the app you started SimCaddie from" + settings},
		{allowed, true, ""},
	} {
		got := ""
		if err := c.answer.problem(c.app); err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%v, app %v: got %q, want %q", c.answer, c.app, got, c.want)
		}
	}

	mac := newFakeMac()
	for answer, asked := range map[permission]int{notAnswered: 1, refused: 0} {
		mac.allowed, mac.asked = answer, 0
		if err := record(t.Context(), mac, "", ignore); err == nil || mac.asked != asked {
			t.Errorf("%v: got %v, asked %d times", answer, err, mac.asked)
		}
	}
	mac.is(t, 0) // nothing is opened without permission
	for _, mac.app = range []bool{true, false} {
		mac.allowed = refused
		if got, want := record(t.Context(), mac, "", ignore), refused.problem(mac.app); got.Error() != want.Error() {
			t.Errorf("app %v: got %v, want %v", mac.app, got, want)
		}
	}
}

func TestDefaultMicChanges(t *testing.T) {
	for name, want := range map[string][]string{"": {deskUID, headsetUID}, desk: {deskUID}} {
		synctest.Test(t, func(t *testing.T) {
			mac := newFakeMac()
			ctx, stop := context.WithCancel(t.Context())
			ended := make(chan error, 1)
			go mac.talk(ctx)
			go func() { ended <- record(ctx, mac, name, ignore) }()
			time.Sleep(5 * time.Second)
			mac.is(t, 1, deskUID)

			mac.change(func() { mac.usual = 2 })
			time.Sleep(5 * time.Second)
			mac.is(t, 1, want...)
			stop()
			if err := <-ended; err != nil {
				t.Error(err)
			}
			time.Sleep(time.Second) // for talk to end
		})
	}
}

func TestMicStops(t *testing.T) {
	for want, broken := range map[string]func(*fakeMac){
		"Headset is unplugged":                 func(m *fakeMac) { m.mics = m.mics[:1] },
		"The microphone stopped sending sound": func(m *fakeMac) { m.hear = nil },
	} {
		synctest.Test(t, func(t *testing.T) {
			mac := newFakeMac()
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			go mac.talk(ctx)
			ended := make(chan error, 1)
			go func() { ended <- record(ctx, mac, headset, ignore) }()
			time.Sleep(5 * time.Second)
			mac.change(func() { broken(mac) })
			time.Sleep(5 * time.Second)
			select {
			case err := <-ended:
				if err == nil || err.Error() != want {
					t.Errorf("got %v, want %s", err, want)
				}
			default:
				t.Errorf("still listening, want %s", want)
			}
			mac.is(t, 0, headsetUID)
			stop()
			time.Sleep(time.Second) // for the others to end
		})
	}
}

func TestStopWhileRecording(t *testing.T) {
	mac := newFakeMac()
	talking, quiet := context.WithCancel(t.Context())
	defer quiet()
	for range 4 {
		go func() {
			for talking.Err() == nil {
				mac.mu.Lock()
				hear := mac.hear
				mac.mu.Unlock()
				if hear != nil {
					hear([]float32{1, 2, 3})
				}
			}
		}()
	}
	for range 50 {
		ctx, stop := context.WithCancel(t.Context())
		heard := 0 // the race detector sees it if this is used after record returns
		err := record(ctx, mac, "", func(rate int, samples []float32) error {
			if rate != 48000 || !slices.Equal(samples, []float32{1, 2, 3}) {
				t.Errorf("heard %d, %v", rate, samples)
			}
			heard++
			if heard == 3 {
				stop()
			}
			return nil
		})
		if err != nil || heard < 3 {
			t.Fatalf("heard %d, %v", heard, err)
		}
		heard = 0
		stop()
	}
}

func TestSlowListener(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		busy := make(chan struct{})
		ended := make(chan error, 1)
		go func() {
			ended <- record(t.Context(), mac, "", func(_ int, samples []float32) error {
				<-busy
				if samples[0] != 1 {
					t.Errorf("heard %v, which came later", samples)
				}
				return errors.New("enough")
			})
		}()
		synctest.Wait()
		samples := []float32{1}
		for range 1000 { // synctest fails if this waits forever
			mac.hear(samples)
			samples[0]++ // Apple uses the memory again
		}
		close(busy)
		if err := <-ended; err == nil || err.Error() != "enough" {
			t.Errorf("got %v", err)
		}
	})
}

func TestKeepsMacAwake(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mac := newFakeMac()
		mac.broken = errors.New("busy")
		if err := record(t.Context(), mac, "", ignore); !errors.Is(err, mac.broken) {
			t.Errorf("got %v", err)
		}
		mac.is(t, 0)

		mac.broken = nil
		ctx, stop := context.WithCancel(t.Context())
		ended := make(chan error, 1)
		go func() { ended <- record(ctx, mac, "", ignore) }()
		synctest.Wait()
		mac.is(t, 1, deskUID)
		stop()
		if err := <-ended; err != nil {
			t.Error(err)
		}
		mac.is(t, 0, deskUID)
	})
}

// TestMacMics asks the real Mac, but opens nothing.
func TestMacMics(t *testing.T) {
	mac, err := apple()
	if err != nil {
		t.Fatal(err)
	}
	mics, usual := mac.microphones()
	for _, m := range mics {
		if m.name == "" || m.uid == "" || strings.ContainsRune(m.name, 0) {
			t.Errorf("%+v", m)
		}
	}
	if usual != 0 && !slices.ContainsFunc(mics, func(m device) bool { return m.id == usual }) {
		t.Errorf("the default microphone %d is not in %+v", usual, mics)
	}
	if got := mac.permission(); got < notAnswered || got > allowed {
		t.Errorf("permission %d", got)
	}
	mac.keepAwake()()
}
