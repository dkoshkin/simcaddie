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
	return strings.ReplaceAll(string(b), "\r\n", "\n") // git on Windows changes the ends of lines
}

func page(t *testing.T) string {
	t.Helper()
	return read(t, "public/index.html")
}

func TestDownloadMatchesRelease(t *testing.T) {
	const link = repo + "/releases/latest/download/simcaddie_windows_amd64.exe"
	if !strings.Contains(page(t), `<a class="primary" href="`+link+`"><b>Download for Windows</b>`) {
		t.Error("the button does not download the program from the latest release")
	}
	const file = `    name_template: '{{ .ProjectName }}_{{ .Os }}_{{ .Arch }}'
    ids:
      - windows
    formats:
      - binary
`
	if !strings.Contains(read(t, "../.goreleaser.yaml"), file) {
		t.Error("the program has another name in a release, so the button's link is broken")
	}
}

// does has what each example on the page has to do.
var does = map[string]phrases.Command{
	"use driver":               {Do: phrases.SelectClub, Arg: "Driver"},
	"use seven iron":           {Do: phrases.SelectClub, Arg: "Iron7"},
	"give me the nine iron":    {Do: phrases.SelectClub, Arg: "Iron9"},
	"switch to pitching wedge": {Do: phrases.SelectClub, Arg: "PitchingWedge"},
	"more club":                {Do: phrases.LongerClub},
	"less club":                {Do: phrases.ShorterClub},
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
	styles := read(t, "public/shared.css") + read(t, "public/style.css")
	for _, m := range regexp.MustCompile(`(?:src|<link[^>]* href)="([^"]+)"`).FindAllStringSubmatch(text, -1) {
		exists(t, m[1])
	}
	for _, m := range regexp.MustCompile(`url\(([^)]+)\)`).FindAllStringSubmatch(styles, -1) {
		exists(t, m[1])
	}
	script := read(t, "public/script.js")
	for _, m := range regexp.MustCompile(`new Audio\('([^']+)'\)`).FindAllStringSubmatch(script, -1) {
		exists(t, m[1])
	}
	outside := regexp.MustCompile(`https?://[^'"\s)]+`).
		FindAllString(script+styles, -1)
	if len(outside) != 0 {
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

// TestSameAsApp checks that the app and the website look the same, and have the same footer.
func TestSameAsApp(t *testing.T) {
	const app = "../internal/app/web/"
	for _, name := range []string{"shared.css", "notices.html", "archivo.woff"} {
		if read(t, "public/"+name) != read(t, app+name) {
			t.Errorf("%s is not the same in site/public and internal/app/web", name)
		}
	}
	footer := regexp.MustCompile(`(?s)<footer>.*</footer>`)
	want := footer.FindString(page(t))
	if want == "" {
		t.Fatal("the page has no footer")
	}
	for _, path := range []string{app + "index.html", "public/notices.html"} {
		if got := footer.FindString(read(t, path)); got != want {
			t.Errorf("%s has another footer:\n%s\nand not:\n%s", path, got, want)
		}
	}
}

// TestNotices checks that each license is linked. hack/site/assemble.sh adds the files to the website.
func TestNotices(t *testing.T) {
	text := read(t, "public/notices.html")
	files, err := filepath.Glob("../licenses/*.txt")
	if err != nil || len(files) == 0 {
		t.Fatalf("no licenses: %v", err)
	}
	for _, file := range files {
		if link := `href="licenses/` + filepath.Base(file) + `"`; !strings.Contains(text, link) {
			t.Errorf("notices.html has no %s", link)
		}
	}
}
