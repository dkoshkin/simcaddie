// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package pureplay

import (
	"errors"
	"net"
	"time"
)

const (
	firstWait   = time.Second
	maxWait     = 30 * time.Second // between attempts to connect
	maxWaitHere = 5 * time.Second  // the same, while Pureplay is not running on this computer
	steadyAfter = 10 * time.Second // a connection that lasted this long starts the wait over
)

// isNoAnswer is whether nothing accepted the connection. Anything else means that Pureplay is running.
func isNoAnswer(err error) bool {
	failed, ok := errors.AsType[*net.OpError](err)
	return ok && failed.Op == "dial"
}

// backoff is how long to wait between attempts to connect.
type backoff struct {
	here bool // Pureplay is on this computer
	next time.Duration
}

func newBackoff(addr string) *backoff {
	return &backoff{here: IsLocal(addr), next: firstWait}
}

// after is the wait after an attempt that ended with err and lasted this long. Trying often is
// only fine while nothing accepts the connection, because Pureplay then never sees it. It is never
// less than asked, which is what Pureplay said to wait.
func (b *backoff) after(err error, lasted, asked time.Duration) time.Duration {
	if lasted > steadyAfter {
		b.next = firstWait
	}
	if isNoAnswer(err) && b.here {
		b.next = min(b.next, maxWaitHere)
	}
	wait := max(b.next, asked)
	b.next = min(b.next*2, maxWait)
	return wait
}
