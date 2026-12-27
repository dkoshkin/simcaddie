// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"io"
	"io/fs"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dkoshkin/simcaddie"
)

// ask sends a request the way a browser on this PC would, unless change says otherwise.
func ask(t *testing.T, a *App, method, path, body string, change ...func(*http.Request)) *http.Response {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), method, "http://127.0.0.1:8772"+path, strings.NewReader(body))
	for _, f := range change {
		f(r)
	}
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, r)
	return w.Result()
}

func text(t *testing.T, resp *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

func TestPage(t *testing.T) {
	a, _ := newTestApp(t)
	for path, part := range map[string]string{
		"/": "<title>SimCaddie</title>", "/app.js": "EventSource", "/style.css": "Archivo", "/api/mics": "[]",
	} {
		resp := ask(t, a, http.MethodGet, path, "")
		if resp.StatusCode != http.StatusOK || !strings.Contains(text(t, resp), part) {
			t.Errorf("%s: %s", path, resp.Status)
		}
	}
}

func TestNoRecording(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.hear("browser 1", 8000, make([]float32, 8000), time.Now()); err != nil {
		t.Fatal(err)
	}
	if resp := ask(t, a, http.MethodGet, "/api/recording.wav", ""); resp.StatusCode != http.StatusNotFound {
		t.Error(resp.Status)
	}
	page := text(t, ask(t, a, http.MethodGet, "/", ""))
	if !strings.Contains(page, "<p>Audio is never saved, and never leaves this PC.</p>") ||
		strings.Contains(page, "recording") {
		t.Error("the page does not say that audio is never saved")
	}
}

// The footer has the same links on the website, where hack/site/assemble.sh puts the same files.
func TestLicenseLinks(t *testing.T) {
	a, _ := newTestApp(t)
	pages := text(t, ask(t, a, http.MethodGet, "/", "")) + text(t, ask(t, a, http.MethodGet, "/notices.html", ""))
	paths, err := fs.Glob(simcaddie.Notices, "licenses/*.txt")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no licenses: %v", err)
	}
	for _, path := range append(paths, "LICENSE.txt", "notices.html") {
		if !strings.Contains(pages, `href="`+path+`"`) {
			t.Errorf("nothing links to %s", path)
		}
		resp := ask(t, a, http.MethodGet, "/"+path, "")
		if resp.StatusCode != http.StatusOK || len(text(t, resp)) < 1000 {
			t.Errorf("%s: %s", path, resp.Status)
		}
	}
}

func TestOnlyThisPC(t *testing.T) {
	a, _ := newTestApp(t)
	for host, want := range map[string]int{
		"127.0.0.1:8772": http.StatusOK, "localhost:8772": http.StatusOK, "[::1]:8772": http.StatusOK,
		"localhost": http.StatusOK, "evil.example:8772": http.StatusForbidden, "192.168.1.5:8772": http.StatusForbidden,
	} {
		resp := ask(t, a, http.MethodGet, "/", "", func(r *http.Request) { r.Host = host })
		if resp.StatusCode != want {
			t.Errorf("%s: got %s, want %d", host, resp.Status, want)
		}
	}
	// Another website, open in the same browser.
	resp := ask(t, a, http.MethodPost, "/api/do", `{"do":"pause","on":true}`, func(r *http.Request) {
		r.Header.Set("Origin", "https://evil.example")
		r.Header.Set("Sec-Fetch-Site", "cross-site")
	})
	if resp.StatusCode != http.StatusForbidden || a.view().Paused {
		t.Errorf("took a command from another website: %s", resp.Status)
	}
}

func TestDo(t *testing.T) {
	a, _ := newTestApp(t)
	if resp := ask(
		t,
		a,
		http.MethodPost,
		"/api/do",
		`{"do":"pause","on":true}`,
	); resp.StatusCode != http.StatusNoContent {
		t.Error(resp.Status)
	}
	if !a.view().Paused {
		t.Error("did not pause")
	}
	resp := ask(t, a, http.MethodPost, "/api/do", `{"do":"carry","name":"7","yards":900}`)
	if got := text(t, resp); got != "Use a carry between 1 and 400 yards, or leave it empty." {
		t.Errorf("%s: %s", resp.Status, got)
	}
	if resp := ask(t, a, http.MethodPost, "/api/do", "{"); resp.StatusCode != http.StatusBadRequest {
		t.Error(resp.Status)
	}
}

func TestEvents(t *testing.T) {
	a, _ := newTestApp(t)
	server := httptest.NewServer(a.Handler())
	defer server.Close()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/api/events", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	lines := bufio.NewScanner(resp.Body)
	next := func() (s State) {
		t.Helper()
		for lines.Scan() {
			if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				if err := json.Unmarshal([]byte(data), &s); err != nil {
					t.Fatal(err)
				}
				return s
			}
		}
		t.Fatal("the stream ended")
		return s
	}
	if s := next(); s.Wake != wake || s.Paused {
		t.Errorf("%+v", s)
	}
	a.say("jupiter go to sleep")
	if s := next(); !s.Paused {
		t.Errorf("%+v", s)
	}
}

func TestBrowserAudio(t *testing.T) {
	a, _ := newTestApp(t)
	const path = "/api/audio?session=1&rate=48000"
	var body []byte
	for _, v := range []float64{0.5, -0.5, math.NaN(), 100} {
		body = binary.LittleEndian.AppendUint32(body, math.Float32bits(float32(v)))
	}
	if resp := ask(t, a, http.MethodPost, path, string(body)); resp.StatusCode != http.StatusNoContent {
		t.Fatal(resp.Status)
	}
	if got := (<-a.audioIn).samples; len(got) != 4 || got[0] != 16383 || got[1] != -16383 || got[2] != 0 ||
		got[3] != 0 {
		t.Errorf("got %v", got)
	}
	for _, bad := range []string{"/api/audio?rate=no", "/api/audio?rate=5"} {
		if resp := ask(t, a, http.MethodPost, bad, string(body)); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %s", bad, resp.Status)
		}
	}
	a.opts.Mic = &fakeMic{} // and the page's microphone was not chosen
	if resp := ask(t, a, http.MethodPost, path, string(body)); resp.StatusCode != http.StatusConflict {
		t.Error(resp.Status)
	}
}
