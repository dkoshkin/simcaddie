// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package update

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	digest            = "sha256:66a5e562088e25aab241ca7b0ac9b613b07f54e61e0afa58da8f4fbfe6bc4856"
	installed, latest = "0.1.0", "0.2.0"
	amd64             = "amd64"
)

// github answers every request in the same way, and gives a Windows checker that asks it.
func github(t *testing.T, version string, answer http.HandlerFunc) *Checker {
	t.Helper()
	server := httptest.NewServer(answer)
	t.Cleanup(server.Close)
	c := New(version)
	c.url, c.os, c.arch = server.URL+"/latest", "windows", amd64
	return c
}

func release(page, digest string) string {
	return fmt.Sprintf(`{"tag_name": "v0.2.0", "html_url": %q, "assets": [
		{"name": "checksums.txt", "digest": %q},
		{"name": "simcaddie_v0.2.0_windows_amd64.exe", "digest": %s}]}`, page, digest, digest)
}

func TestLatest(t *testing.T) {
	const page = pages + "v0.2.0"
	quoted := `"` + digest + `"`
	good := release(page, quoted)
	for name, x := range map[string]struct {
		running, answer string
		status          int
		offered, failed bool
	}{
		"newer":             {installed, good, http.StatusOK, true, false},
		"same":              {latest, good, http.StatusOK, false, false},
		"older":             {"0.3.0", good, http.StatusOK, false, false},
		"no file for this":  {installed, strings.ReplaceAll(good, "windows", "darwin"), http.StatusOK, false, false},
		"only the zip":      {installed, strings.ReplaceAll(good, ".exe", ".zip"), http.StatusOK, false, false},
		"no files yet":      {installed, `{"tag_name": "v0.2.0", "html_url": "` + page + `"}`, http.StatusOK, false, false},
		"no digest":         {installed, release(page, "null"), http.StatusOK, false, false},
		"strange digest":    {installed, release(page, `"md5:1"`), http.StatusOK, false, false},
		"page elsewhere":    {installed, release("https://evil.example/v0.2.0", quoted), http.StatusOK, false, false},
		"script for a page": {installed, release("javascript:alert(1)", quoted), http.StatusOK, false, false},
		"strange version":   {installed, strings.ReplaceAll(good, latest, "next"), http.StatusOK, false, false},
		"prerelease":        {installed, strings.ReplaceAll(good, latest, "0.2.0-rc.1"), http.StatusOK, false, false},
		"another kind":      {installed, `[]`, http.StatusOK, false, true},
		"not JSON":          {installed, `<html>`, http.StatusOK, false, true},
		"cut off":           {installed, good[:len(good)-5], http.StatusOK, false, true},
		"refused":           {installed, good, http.StatusForbidden, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			c := github(t, x.running, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(x.status)
				_, _ = io.WriteString(w, x.answer)
			})
			got, err := c.Latest(t.Context())
			if (err != nil) != x.failed || (got != nil) != x.offered {
				t.Fatalf("got %+v, %v", got, err)
			}
			if got != nil && *got != (Release{Version: latest, URL: page}) {
				t.Errorf("got %+v", got)
			}
		})
	}
}

func TestFileName(t *testing.T) {
	for _, x := range []struct{ system, arch, want string }{
		{"windows", amd64, "simcaddie_v0.2.0_windows_amd64.exe"},
		{"darwin", amd64, "simcaddie_v0.2.0_darwin_amd64.zip"},
		{"darwin", "arm64", "simcaddie_v0.2.0_darwin_arm64.zip"},
	} {
		if got := fileName(latest, x.system, x.arch); got != x.want {
			t.Errorf("got %s, want %s", got, x.want)
		}
	}
}

func TestNewer(t *testing.T) {
	for _, x := range []struct {
		version, than string
		want          bool
	}{
		{"0.10.0", "0.9.0", true},
		{"0.9.0", "0.10.0", false},
		{"1.0.0", "0.99.99", true},
		{"0.1.10", "0.1.9", true},
		{"v0.2.0", installed, true},
		{latest, latest, false},
		{latest, "dev", false},
		{"0.2", installed, false},
		{"99999999999999999999.0.0", installed, false},
	} {
		if got := newer(x.version, x.than); got != x.want {
			t.Errorf("newer(%q, %q) = %v", x.version, x.than, got)
		}
	}
}

func TestNoCheckForDevBuilds(t *testing.T) {
	for _, version := range []string{"dev", "0.2.0-dev", ""} {
		c := github(t, version, func(http.ResponseWriter, *http.Request) { t.Errorf("%q asked GitHub", version) })
		if got, err := c.Latest(t.Context()); got != nil || err != nil {
			t.Errorf("%q: got %+v, %v", version, got, err)
		}
	}
}

func TestCheckIsAnonymous(t *testing.T) {
	asked := false
	c := github(t, installed, func(w http.ResponseWriter, r *http.Request) {
		asked = true
		body, err := io.ReadAll(r.Body)
		if err != nil || len(body) != 0 || r.Method != http.MethodGet || r.URL.RawQuery != "" {
			t.Errorf("%s %s with %q, %v", r.Method, r.URL, body, err)
		}
		want := map[string]string{
			"Accept": "application/vnd.github+json", "Accept-Encoding": "gzip", "User-Agent": "SimCaddie",
		}
		for name := range r.Header {
			if r.Header.Get(name) != want[name] {
				t.Errorf("sent %s: %s", name, r.Header.Get(name))
			}
		}
		_, _ = io.WriteString(w, "{}")
	})
	if _, err := c.Latest(t.Context()); err != nil || !asked {
		t.Errorf("asked %v, %v", asked, err)
	}
}
