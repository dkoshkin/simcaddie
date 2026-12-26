// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package site has the tests of the website in public. It is plain HTML, so there is nothing to build.
package site

import (
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dkoshkin/simcaddie/internal/config"
	"github.com/dkoshkin/simcaddie/internal/phrases"
)

const repo = "https://github.com/dkoshkin/simcaddie"

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path) //nolint:gosec // The paths are in this file.
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func page(t *testing.T) string {
	t.Helper()
	return read(t, "public/index.html")
}

func TestDownloadMatchesRelease(t *testing.T) {
	m := regexp.MustCompile(`endsWith\('([^']+)'\)`).FindStringSubmatch(read(t, "public/script.js"))
	if m == nil {
		t.Fatal("the script does not look for a file")
	}
	release := read(t, "../.goreleaser.yaml")
	const name = `'{{ .ProjectName }}_v{{ trimprefix .Version "v" }}_{{ .Os }}_{{ .Arch }}'`
	if !strings.Contains(release, "name_template: &name "+name) || strings.Count(release, "- zip") != 2 ||
		strings.Count(release, "- binary") != 1 {
		t.Fatal("the files of a release have other names now: change the script and this test")
	}
	for file, want := range map[string]bool{
		"simcaddie_v0.1.0_windows_amd64.exe": true,
		"simcaddie_v0.1.0_windows_amd64.zip": false,
		"simcaddie_v0.1.0_darwin_amd64.zip":  false,
		"simcaddie_v0.1.0_darwin_arm64.zip":  false,
		"checksums.txt":                      false,
	} {
		if strings.HasSuffix(file, m[1]) != want {
			t.Errorf("%s: chosen is %v", file, !want)
		}
	}
}

func TestDownloadWorksWithoutScript(t *testing.T) {
	if !strings.Contains(page(t), `<a id="download" class="primary" href="`+repo+`/releases/latest">`) {
		t.Error("the download button does not link to the latest release")
	}
}

// does has what each example on the page has to do.
var does = map[string]phrases.Command{
	"use driver":               {Do: phrases.SelectClub, Arg: "Driver"},
	"use seven iron":           {Do: phrases.SelectClub, Arg: "Iron7"},
	"give me the nine iron":    {Do: phrases.SelectClub, Arg: "Iron9"},
	"switch to pitching wedge": {Do: phrases.SelectClub, Arg: "PitchingWedge"},
	"aim a little right":       {Do: phrases.NudgeAim, FeetRight: 6},
	"aim left":                 {Do: phrases.NudgeAim, FeetRight: -15},
	"aim left ten feet":        {Do: phrases.NudgeAim, FeetRight: -10},
	"reset aim":                {Do: phrases.ResetAim},
	"take a mulligan":          {Do: phrases.PressKey, Arg: "ctrl+m"},
	"show me the flyover":      {Do: phrases.PressKey, Arg: "o"},
	"show me the heat map":     {Do: phrases.PressKey, Arg: "y"},
	"show me the scorecard":    {Do: phrases.PressKey, Arg: "t"},
}

func TestPageCommandsWork(t *testing.T) {
	book := phrases.New(config.DefaultWake, phrases.DefaultKeys(), nil, func(string) bool { return true })
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`<q>(.*?)</q>`).FindAllStringSubmatch(page(t), -1) {
		// Only the demo says the wake word each time.
		said := strings.TrimPrefix(html.UnescapeString(m[1]), "Hey, ")
		seen[said] = true
		want, ok := does[said]
		if !ok {
			t.Errorf("%q: add what it does to this test", said)
			continue
		}
		var words []phrases.Word
		for w := range strings.FieldsSeq(said) {
			words = append(words, phrases.Word{Text: w, Conf: 1})
		}
		got, ok := book.Find(words)
		if !ok || got.Do != want.Do || got.FeetRight != want.FeetRight || (want.Arg != "" && got.Arg != want.Arg) {
			t.Errorf("%q does %+v, and not %+v", said, got, want)
		}
	}
	for said := range does {
		if !seen[said] {
			t.Errorf("%q is not on the page", said)
		}
	}
}

func TestPageFiles(t *testing.T) {
	text := page(t)
	for _, m := range regexp.MustCompile(`(?:src|<link[^>]* href)="([^"]+)"`).FindAllStringSubmatch(text, -1) {
		exists(t, m[1])
	}
	for _, m := range regexp.MustCompile(`url\(([^)]+)\)`).FindAllStringSubmatch(read(t, "public/style.css"), -1) {
		exists(t, m[1])
	}
	script := read(t, "public/script.js")
	for _, m := range regexp.MustCompile(`new Audio\('([^']+)'\)`).FindAllStringSubmatch(script, -1) {
		exists(t, m[1])
	}
	outside := regexp.MustCompile(`https?://[^'"\s)]+`).FindAllString(script+read(t, "public/style.css"), -1)
	const releases = "https://api.github.com/repos/dkoshkin/simcaddie/releases/latest"
	if len(outside) != 1 || outside[0] != releases {
		t.Errorf("loads something from another site: %q", outside)
	}
}

// exists checks a file that the page uses. The path has to be relative, because previews are in a folder.
func exists(t *testing.T, path string) {
	t.Helper()
	if strings.Contains(path, ":") || strings.HasPrefix(path, "/") {
		t.Errorf("%s is not a relative path", path)
		return
	}
	if _, err := os.Stat(filepath.Join("public", path)); err != nil {
		t.Error(err)
	}
}

func TestPageIsHonest(t *testing.T) {
	text := page(t)
	for _, want := range []string{"Not affiliated with Pureplay.", "Download for Windows"} {
		if !strings.Contains(text, want) {
			t.Errorf("the page does not say %q", want)
		}
	}
	if m := regexp.MustCompile(`(?i)\b(macs?|macos|macbook|apple)\b`).FindString(text); m != "" {
		t.Errorf("the page is only about Windows, but mentions %q", m)
	}
}

func TestDemo(t *testing.T) {
	text := page(t)
	if strings.Contains(text, "<audio") || strings.Contains(text, "demo.wav") {
		t.Error("the page itself loads the sound, before play is pressed")
	}
	script := read(t, "public/script.js")
	start := strings.Index(script, "function play()")
	if i := strings.Index(script, "demo.wav"); start < 0 || i < start || strings.Count(script, "play()") != 3 {
		t.Error("the script loads the sound before play is pressed")
	}
	info, err := os.Stat("public/demo.wav")
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() > 500_000 {
		t.Errorf("the sound is %d bytes", info.Size())
	}
}

func TestSourceCodeLink(t *testing.T) {
	_, footer, _ := strings.Cut(page(t), "<footer>")
	if !strings.Contains(footer, `<a href="`+repo+`">Source code</a>`) {
		t.Error("the bottom of the page does not link to the source code")
	}
}
