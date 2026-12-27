// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	micRate    = 48000
	micChunk   = micRate / 20    // samples, or 50 ms
	micSilence = 3 * time.Second // without any audio, not even silence
)

// errMicStopped is for a microphone that is there and sends nothing.
//
//nolint:staticcheck // The page shows it as it is.
var errMicStopped = errors.New("The microphone stopped sending sound")

// notFound is for a device that is not there. Without a name it is the default microphone.
func notFound(name string) error {
	if name == "" {
		return errors.New("No microphone found") //nolint:staticcheck // The page shows it as it is.
	}
	return fmt.Errorf("%s is unplugged", name)
}

// micBuffers are what Windows records into, one after another and then again from the first.
type micBuffers interface {
	count() int
	// wait returns when one may be full, or after a moment.
	wait()
	// recorded is what is in a buffer, once it is full.
	recorded(i int) (samples []int16, isFull bool)
	// reuse has it filled again.
	reuse(i int) error
}

// readBuffers passes on what is recorded until ctx is done, and then returns nil. The samples are only
// valid during the call.
func readBuffers(ctx context.Context, mic micBuffers, heard func(rate int, samples []float32) error) error {
	next, last := 0, time.Now()
	chunk := make([]float32, micChunk)
	for ctx.Err() == nil {
		mic.wait()
		for {
			samples, isFull := mic.recorded(next)
			if !isFull {
				break
			}
			if len(samples) > 0 { // or the microphone is closing
				for i, v := range samples {
					chunk[i] = float32(v) / 32768
				}
				if err := heard(micRate, chunk[:len(samples)]); err != nil {
					return err
				}
				last = time.Now()
			}
			if err := mic.reuse(next); err != nil {
				return err
			}
			next = (next + 1) % mic.count()
		}
		if time.Since(last) > micSilence {
			return errMicStopped
		}
	}
	return nil
}
