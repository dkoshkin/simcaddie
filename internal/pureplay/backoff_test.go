// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package pureplay

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestRetryWait(t *testing.T) {
	const nobody = "127.0.0.1:1"
	_, closed := wsDial(t.Context(), nobody, "binary")
	if closed == nil {
		t.Fatal("something listens on port 1")
	}
	ended := errors.New("Pureplay closed the connection")
	for name, x := range map[string]struct {
		addr   string
		err    error
		lasted time.Duration
		asked  time.Duration
		want   []time.Duration // in seconds
	}{
		"nothing listens here":      {nobody, closed, 0, 0, []time.Duration{1, 2, 4, 5, 5, 5}},
		"nothing listens elsewhere": {"192.168.1.50:9770", closed, 0, 0, []time.Duration{1, 2, 4, 8, 16, 30, 30}},
		"by name":                   {"sim-pc:9770", closed, 0, 0, []time.Duration{1, 2, 4, 8, 16, 30, 30}},
		"closed by Pureplay":        {nobody, ended, 0, 0, []time.Duration{1, 2, 4, 8, 16, 30, 30}},
		"was connected":             {nobody, ended, time.Minute, 0, []time.Duration{1, 1, 1}},
		"told to wait":              {nobody, ended, 0, 7 * time.Second, []time.Duration{7, 7, 7, 8, 16}},
	} {
		b := newBackoff(x.addr)
		got := make([]time.Duration, len(x.want))
		for i := range got {
			got[i] = b.after(x.err, x.lasted, x.asked) / time.Second
		}
		if !slices.Equal(got, x.want) {
			t.Errorf("%s: waited %d, want %d", name, got, x.want)
		}
	}
}

// attempts counts how often connecting failed.
type attempts struct {
	Handler
	n atomic.Int32
}

func (a *attempts) Disconnected(Disconnect) { a.n.Add(1) }

func TestKeepsTryingHere(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var tried attempts
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { NewClient("127.0.0.1:1", "test", "", &tried).Run(ctx); close(done) }()
		time.Sleep(time.Hour)
		stop()
		<-done
		if n := tried.n.Load(); n < 700 { // one every 5 seconds
			t.Errorf("only tried %d times in an hour", n)
		}
	})
}
