// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package helpers has what the tests of more than one package need. It imports nothing from the app
// but phrases, so that almost every package can use it.
package helpers

import (
	"bytes"
	"context"
	"log"
	"net"
	"os"
	"testing"
	"time"
)

// Until waits until something is true, and fails the test if that takes longer than the limit.
func Until(tb testing.TB, limit time.Duration, what string, ok func() bool) {
	tb.Helper()
	for end := time.Now().Add(limit); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	tb.Fatalf("never happened: %s", what)
}

// Background runs something until the test ends, or until stop is called. Both wait for it to return.
func Background(tb testing.TB, run func(ctx context.Context)) (stop func()) {
	tb.Helper()
	ctx, cancel := context.WithCancel(tb.Context())
	done := make(chan struct{})
	go func() { defer close(done); run(ctx) }()
	stop = func() { cancel(); <-done }
	tb.Cleanup(stop)
	return stop
}

// CaptureLog gives what is logged during the test.
func CaptureLog(tb testing.TB) *bytes.Buffer {
	tb.Helper()
	var logged bytes.Buffer
	log.SetOutput(&logged)
	tb.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &logged
}

// FreeAddr is an address on this computer that nothing listens on.
func FreeAddr(tb testing.TB) string {
	tb.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		tb.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().String()
}

// ThisProgram is the file of the running tests, for a test that needs a program that runs on every system.
func ThisProgram(tb testing.TB) []byte {
	tb.Helper()
	path, err := os.Executable()
	if err != nil {
		tb.Fatal(err)
	}
	data, err := os.ReadFile(path) //nolint:gosec // These tests.
	if err != nil {
		tb.Fatal(err)
	}
	return data
}
