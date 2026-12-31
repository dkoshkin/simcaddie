// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package update finds newer versions of the app on GitHub, and installs them.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Where releases come from. The e2e tests build a program with another address, using -ldflags. This
// must never be a flag or a setting, because whoever can change it can install any program.
var (
	latestURL = "https://api.github.com/repos/dkoshkin/simcaddie/releases/latest"
	releases  = "https://github.com/dkoshkin/simcaddie/releases"
)

const (
	userAgent = "simcaddie" // GitHub refuses requests without one

	timeout   = 30 * time.Second
	maxAnswer = 4 << 20

	digestPrefix = "sha256:"
)

var (
	versionForm = regexp.MustCompile(`^v?(\d{1,9})\.(\d{1,9})\.(\d{1,9})$`)
	digestForm  = regexp.MustCompile(`^` + digestPrefix + `[0-9a-f]{64}$`)
)

// Release is a version that can be downloaded.
type Release struct {
	Version string `json:"version"` // such as 0.2.0
	URL     string `json:"url"`     // its page on GitHub
	Notes

	Published time.Time `json:"-"` // or zero when GitHub does not say
	IsPatch   bool      `json:"-"` // only the last number is higher than in the running version

	file   string // the address of the file for this computer
	size   int64
	sha256 string // in hex
}

// Checker asks GitHub for releases.
type Checker struct {
	version  string // of the running app
	url      string
	os, arch string
	client   *http.Client
}

// New is for the running version of the app, on this computer.
func New(version string) *Checker {
	return &Checker{
		version: version, url: latestURL, os: runtime.GOOS, arch: runtime.GOARCH,
		client: &http.Client{Timeout: timeout},
	}
}

// answer is what GitHub says about a release.
type answer struct {
	Tag       string  `json:"tag_name"`
	URL       string  `json:"html_url"`
	Published string  `json:"published_at"` // not a time, so that a strange one does not hide the release
	Body      any     `json:"body"`         // the notes. Any type, for the same reason
	Assets    []asset `json:"assets"`
}

// asset is one of the files of a release.
type asset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}

// Latest gives the latest release when it is newer than the running app and has a file for this
// computer, and otherwise nil. Development builds never ask.
func (c *Checker) Latest(ctx context.Context) (*Release, error) {
	if parse(c.version) == nil {
		return nil, nil
	}
	latest, err := c.ask(ctx)
	if err != nil {
		return nil, err
	}
	return c.pick(latest), nil
}

// ask gets the latest release from GitHub.
func (c *Checker) ask(ctx context.Context) (*answer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, http.NoBody)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var latest answer
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&latest); err != nil {
		return nil, fmt.Errorf("read GitHub's answer: %w", err)
	}
	return &latest, nil
}

// pick gives the release when it is one to offer to the player, or nil. Everything in it has to be exactly
// as expected, because the app installs it.
func (c *Checker) pick(latest *answer) *Release {
	if !IsNewer(latest.Tag, c.version) || latest.URL != releases+"/tag/"+latest.Tag {
		return nil
	}
	version := strings.TrimPrefix(latest.Tag, "v")
	file := fileName(version, c.os, c.arch)
	published, _ := time.Parse(time.RFC3339, latest.Published) // or zero
	body, _ := latest.Body.(string)                            // or empty
	for _, a := range latest.Assets {
		isOurs := a.Name == file && a.URL == releases+"/download/"+latest.Tag+"/"+file
		if isOurs && digestForm.MatchString(a.Digest) {
			return &Release{
				Version:   version,
				URL:       latest.URL,
				Notes:     readNotes(body),
				Published: published,
				IsPatch:   isPatch(version, c.version),
				file:      a.URL,
				size:      a.Size,
				sha256:    strings.TrimPrefix(a.Digest, digestPrefix),
			}
		}
	}
	return nil // GoReleaser is still adding the files
}

// fileName is what .goreleaser.yaml calls the file for a system: the program itself for Windows, with
// the same name in every release, and a zip with the .app for a Mac.
func fileName(version, system, arch string) string {
	if system == "windows" {
		return fmt.Sprintf("simcaddie_%s_%s.exe", system, arch)
	}
	return fmt.Sprintf("simcaddie_v%s_%s_%s.zip", version, system, arch)
}

// IsNewer is whether one version comes after another. It is false when either is not a release.
func IsNewer(version, than string) bool {
	a, b := parse(version), parse(than)
	return a != nil && b != nil && slices.Compare(a, b) > 0
}

// isPatch is whether a version is newer than another one, and only in its last number.
func isPatch(version, than string) bool {
	return IsNewer(version, than) && slices.Equal(parse(version)[:2], parse(than)[:2])
}

// parse gives the numbers of a release, or nil for anything else.
func parse(version string) []int {
	parts := versionForm.FindStringSubmatch(version)
	if parts == nil {
		return nil
	}
	numbers := make([]int, 3)
	for i := range numbers {
		numbers[i], _ = strconv.Atoi(parts[i+1]) // the pattern only has numbers that fit
	}
	return numbers
}
