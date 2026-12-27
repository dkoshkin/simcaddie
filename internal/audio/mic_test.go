// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

// fakeBuffers fills its buffers in turn, one in each wait. A nil recording is a wait without one.
type fakeBuffers struct {
	recordings [][]int16
	full       [2][]int16
	next       int
	reused     []int
	broken     error // what reuse gives
}

func (*fakeBuffers) count() int { return 2 }

func (b *fakeBuffers) wait() {
	time.Sleep(50 * time.Millisecond)
	if len(b.recordings) == 0 {
		return
	}
	if r := b.recordings[0]; r != nil {
		b.full[b.next] = r
		b.next = (b.next + 1) % len(b.full)
	}
	b.recordings = b.recordings[1:]
}

func (b *fakeBuffers) recorded(i int) (samples []int16, isFull bool) {
	return b.full[i], b.full[i] != nil
}

func (b *fakeBuffers) reuse(i int) error {
	b.full[i] = nil
	b.reused = append(b.reused, i)
	return b.broken
}

func TestReadBuffers(t *testing.T) {
	recordings := [][]int16{{16384, -32768}, nil, {}, {1}, {8192}}
	broken := errors.New("broken")
	for name, x := range map[string]struct {
		refuse, broken error
		stop           time.Duration // when to stop, or 0 to go on
		heard          []float32
		reused         []int
		want           error
	}{
		"until it stops sending": {
			heard: []float32{0.5, -1, 1.0 / 32768, 0.25}, reused: []int{0, 1, 0, 1}, want: errMicStopped,
		},
		"until the app stops": {
			stop: 210 * time.Millisecond, heard: []float32{0.5, -1, 1.0 / 32768, 0.25}, reused: []int{0, 1, 0, 1},
		},
		"the app refuses it": {refuse: broken, heard: []float32{0.5, -1}, want: broken},
		"cannot be reused":   {broken: broken, heard: []float32{0.5, -1}, reused: []int{0}, want: broken},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, stop := context.WithCancel(t.Context())
				defer stop()
				if x.stop > 0 {
					time.AfterFunc(x.stop, stop)
				}
				mic := &fakeBuffers{recordings: slices.Clone(recordings), broken: x.broken}
				var heard []float32
				err := readBuffers(ctx, mic, func(rate int, samples []float32) error {
					if rate != micRate {
						t.Errorf("got a rate of %d", rate)
					}
					heard = append(heard, samples...)
					return x.refuse
				})
				if !errors.Is(err, x.want) {
					t.Errorf("got %v, want %v", err, x.want)
				}
				if !slices.Equal(heard, x.heard) || !slices.Equal(mic.reused, x.reused) {
					t.Errorf("heard %v and reused %v, want %v and %v", heard, mic.reused, x.heard, x.reused)
				}
			})
		})
	}
}
