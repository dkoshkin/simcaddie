// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/dkoshkin/simcaddie/test/helpers"
)

func TestRunVersion(t *testing.T) {
	var out bytes.Buffer
	if err := run(t.Context(), []string{"-version"}, &out); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), appVersion+"\n"; got != want {
		t.Errorf("run(-version) printed %q, want %q", got, want)
	}
}

func TestDevVersion(t *testing.T) {
	commit := func(hash string) *debug.BuildInfo {
		return &debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: hash}}}
	}
	for _, x := range []struct {
		name string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{"commit", commit("b140b8b0123456789"), true, "dev-b140b8b"},
		{"no commit", &debug.BuildInfo{}, true, "dev"},
		{"no build info", nil, false, "dev"},
	} {
		if got := devVersion(x.info, x.ok); got != x.want {
			t.Errorf("%s: got %q, want %q", x.name, got, x.want)
		}
	}
}

func TestRunBadFlag(t *testing.T) {
	if err := run(t.Context(), []string{"-dance"}, io.Discard); err == nil {
		t.Error("accepted an unknown flag")
	}
}

// ownHome keeps a test away from the folders of whoever runs it.
func ownHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(name, home)
	}
	return home
}

// TestRun starts everything, waits until it is listening for speech, and quits.
func TestRun(t *testing.T) {
	home := ownHome(t)
	t.Chdir(".") // starting the speech engine changes folder, and this puts it back

	addr, game := helpers.FreeAddr(t), helpers.FreeAddr(t)
	data := filepath.Join(home, "data")
	ctx, quit := context.WithCancel(t.Context())
	defer quit()
	ended := make(chan error, 1)
	go func() {
		ended <- run(ctx, []string{background, "-addr", addr, "-pureplay", game, "-data", data}, io.Discard)
	}()

	waitForSpeech(t, "http://"+addr+"/api/events")
	quit()
	select {
	case err := <-ended:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("did not quit")
	}
	if _, err := os.Stat(filepath.Join(data, "log.txt")); err != nil {
		t.Error(err)
	}
}

func waitForSpeech(t *testing.T, events string) {
	t.Helper()
	helpers.Until(t, time.Minute, "speech recognition started", func() bool { return speechIsReady(t, events) })
}

// speechIsReady follows the events until speech is ready. It returns false if nothing answers yet.
func speechIsReady(t *testing.T, events string) bool {
	t.Helper()
	ctx, stop := context.WithTimeout(t.Context(), time.Minute)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, events, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	lines := bufio.NewScanner(resp.Body)
	for lines.Scan() {
		if strings.Contains(lines.Text(), `"speech":{"ok":true`) {
			return true
		}
	}
	return false
}
