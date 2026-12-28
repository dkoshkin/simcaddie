// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

// signal wakes up the goroutine that waits for it. Sending it again before that changes nothing, so the
// receiver has to look at what is wanted now, and not count signals.
type signal chan struct{}

func newSignal() signal { return make(signal, 1) }

// send never waits.
func (s signal) send() {
	select {
	case s <- struct{}{}:
	default:
	}
}

// clear forgets a signal for something that the receiver already knows.
func (s signal) clear() {
	select {
	case <-s:
	default:
	}
}
