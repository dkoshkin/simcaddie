// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"time"
)

const (
	micRate     = 48000
	micCheck    = time.Second     // how often to look for an unplugged or another default microphone
	micSilence  = 3 * time.Second // without any audio, not even silence
	micBacklog  = 40              // pieces of 50 ms, for when the app cannot keep up
	micSettings = "System Settings > Privacy & Security > Microphone"
)

// permission is AVFoundation's answer to whether this app may use the microphone.
type permission int

const (
	notAnswered permission = iota
	restricted             // by a policy
	refused
	allowed
)

// device is a microphone or a speaker. Its uid stays the same, and its id is new each time it is plugged in.
type device struct {
	id        uint32
	uid, name string
}

// macOS is what recording needs from the Mac.
type macOS interface {
	permission() permission
	// ask makes macOS show its question, and does not wait for the answer.
	ask()
	// isApp is whether macOS knows this program as SimCaddie, and not as the terminal it runs in.
	isApp() bool
	// microphones has all of them, and the id of the default one or 0.
	microphones() (mics []device, usual uint32)
	// open passes on audio until shut is called. The samples are only valid during the call.
	open(uid string, hear func(samples []float32)) (shut func(), err error)
	keepAwake() (letGo func())
}

// Mic is the Mac's microphones, through Core Audio.
type Mic struct{}

// List names the microphones.
func (Mic) List() []string {
	mac, err := apple()
	if err != nil {
		return nil
	}
	mics, _ := mac.microphones()
	names := make([]string, len(mics))
	for i, m := range mics {
		names[i] = m.name
	}
	return names
}

// Record passes on what a microphone hears until ctx is done, and then returns nil. The samples are
// only valid during the call. An empty name is the default microphone.
func (Mic) Record(ctx context.Context, name string, heard func(rate int, samples []float32) error) error {
	mac, err := apple()
	if err != nil {
		return err
	}
	return record(ctx, mac, name, heard)
}

// problem is what the player has to do first. Without permission macOS gives silence, and no error.
//
//nolint:staticcheck // The page shows these as they are.
func (p permission) problem(isApp bool) error {
	switch {
	case p == allowed:
		return nil
	case p == notAnswered:
		return errors.New("Allow the microphone when macOS asks")
	case isApp:
		return errors.New("Allow the microphone for SimCaddie in " + micSettings)
	}
	return errors.New("Allow the microphone for the app you started SimCaddie from in " + micSettings)
}

func findMic(mac macOS, name string) (device, error) {
	mics, usual := mac.microphones()
	i := slices.IndexFunc(mics, func(m device) bool {
		if name == "" {
			return m.id == usual
		}
		return m.name == name
	})
	switch {
	case i >= 0:
		return mics[i], nil
	case name == "":
		return device{}, errors.New("No microphone found") //nolint:staticcheck // The page shows it as it is.
	}
	return device{}, fmt.Errorf("%s is unplugged", name)
}

func record(ctx context.Context, mac macOS, name string, heard func(int, []float32) error) error {
	answer := mac.permission()
	if answer == notAnswered {
		mac.ask()
	}
	if err := answer.problem(mac.isApp()); err != nil {
		return err
	}
	for ctx.Err() == nil {
		mic, err := findMic(mac, name)
		if err != nil {
			return err
		}
		log.Printf("microphone: listening to %q", mic.name)
		if err := listen(ctx, mac, name, mic, heard); err != nil {
			return err
		}
	}
	return nil
}

// listen returns nil when ctx is done, or when the name now stands for another microphone.
func listen(ctx context.Context, mac macOS, name string, mic device, heard func(int, []float32) error) error {
	defer mac.keepAwake()()
	audio := make(chan []float32, micBacklog)
	shut, err := mac.open(mic.uid, func(samples []float32) {
		select {
		case audio <- slices.Clone(samples):
		default: // never hold up Apple's thread
		}
	})
	if err != nil {
		return err
	}
	defer shut()

	check := time.NewTicker(micCheck)
	defer check.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return nil
		case samples := <-audio:
			if err := heard(micRate, samples); err != nil {
				return err
			}
			last = time.Now()
		case <-check.C:
			if now, err := findMic(mac, name); err != nil || now != mic {
				return err
			}
			if time.Since(last) > micSilence {
				//nolint:staticcheck // The page shows it as it is.
				return errors.New("The microphone stopped sending sound")
			}
		}
	}
}
