// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

const (
	headset   = "Headset"
	unplugged = "Headset is unplugged"
)

// fakeMic has two microphones, and only ever hears the same sound.
type fakeMic struct {
	mu     sync.Mutex
	broken error
	opened []string
	open   []string // now
	sound  float32
	ending error // what closing one gives
}

func (*fakeMic) List() []string { return []string{"Desk", headset} }

func (m *fakeMic) Record(ctx context.Context, name string, heard func(int, []float32) error) error {
	m.mu.Lock()
	m.opened = append(m.opened, name)
	broken := m.broken
	if broken == nil {
		m.open = append(m.open, cmp.Or(name, defaultMic))
	}
	m.mu.Unlock()
	if broken != nil {
		return broken
	}
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.open = m.open[:len(m.open)-1]
	}()
	for ctx.Err() == nil {
		if err := heard(48000, slices.Repeat([]float32{m.sound}, 2400)); err != nil {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
	return m.ending
}

func (m *fakeMic) setBroken(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.broken = err
}

func TestNativeMic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := newTestApp(t)
		mic := &fakeMic{}
		a.opts.Mic = mic
		opened := func(want ...string) {
			t.Helper()
			time.Sleep(time.Second)
			mic.mu.Lock()
			defer mic.mu.Unlock()
			if !slices.Equal(mic.opened, want) {
				t.Fatalf("opened %q, want %q", mic.opened, want)
			}
		}
		is := func(want string) {
			t.Helper()
			if got := a.view().Mic.Text; got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		}
		choose := func(x action) {
			t.Helper()
			x.Do = doMic
			if err := a.act(&x); err != nil {
				t.Fatal(err)
			}
		}
		a.handler.Connected("token", true)
		is(micStarting)
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { a.runMic(ctx); close(done) }()
		opened("")
		is("Listening")

		choose(action{Name: headset})
		opened("", headset)

		mic.setBroken(errors.New(unplugged))
		choose(action{Name: headset}) // opens it again
		opened("", headset, headset)
		is(unplugged)

		mic.setBroken(nil)
		time.Sleep(micRetry) // it is plugged in again
		opened("", headset, headset, headset)
		is("Listening")

		choose(action{On: true}) // the page's microphone
		opened("", headset, headset, headset)
		is("Off")

		choose(action{})
		opened("", headset, headset, headset, "")
		stop()
		<-done
	})
}

// TestOldSettingsUseNativeMic has settings from a Mac without its own microphone, which kept the
// choice in the browser.
func TestOldSettingsUseNativeMic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	old := `{"token": "PPA-1", "wake": "hey", "mic": {"browser": false, "name": ""}, "sounds": true}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	mic := &fakeMic{}
	a, err := New(&Options{SettingsPath: path, Mic: mic})
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { a.runMic(ctx); close(done) }()
	a.handler.Connected("PPA-1", true)
	until(t, "listening", func() bool { return a.view().Mic.OK })
	stop()
	<-done
	if !slices.Equal(mic.opened, []string{""}) {
		t.Errorf("opened %q, want only the default microphone", mic.opened)
	}
}
