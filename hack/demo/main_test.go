// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dkoshkin/simcaddie/internal/audio"
	"github.com/dkoshkin/simcaddie/internal/config"
	"github.com/dkoshkin/simcaddie/internal/phrases"
	"github.com/dkoshkin/simcaddie/internal/speech"
)

// shown is what the demo shows for each of the lines.
var shown = []phrases.Command{
	{Do: phrases.SelectClub, Arg: "Iron7"},
	{Do: phrases.NudgeAim, FeetRight: -15},
	{Do: phrases.PressKey, Arg: "ctrl+m"},
}

func same(got, want phrases.Command) bool {
	return got.Do == want.Do && got.FeetRight == want.FeetRight && (want.Arg == "" || got.Arg == want.Arg)
}

func TestDemoLines(t *testing.T) {
	page, err := os.ReadFile("../../site/public/index.html")
	if err != nil {
		t.Fatal(err)
	}
	book := phrases.New(config.DefaultWake, phrases.DefaultKeys(), nil, func(string) bool { return true })
	for i, l := range lines {
		var words []phrases.Word
		for w := range strings.FieldsSeq(strings.TrimPrefix(l.say, "Hey, ")) {
			words = append(words, phrases.Word{Text: w, Conf: 1})
		}
		if got, ok := book.Find(words); !ok || !same(got, shown[i]) {
			t.Errorf("%q does %+v", l.say, got)
		}
		_, step, ok := strings.Cut(string(page), fmt.Sprintf(`<li data-at="%.1f"`, l.at))
		step, _, _ = strings.Cut(step, "</li>")
		if !ok || !strings.Contains(step, "<q>"+l.say+"</q>") {
			t.Errorf("the page does not say %q at %.1f s", l.say, l.at)
		}
	}
	if !strings.Contains(string(page), fmt.Sprintf(`<li data-at="%.1f" data-done="%.1f">You hit it.`, hitAt, hitAt)) {
		t.Errorf("the page does not hit the ball at %.1f s", hitAt)
	}
}

// TestDemoVoice has the app's own speech engine listen to the sound that is on the website.
func TestDemoVoice(t *testing.T) {
	wav, err := os.ReadFile("../../site/public/demo.wav")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(".") // starting the engine changes folder, and this goes back afterwards
	model, err := speech.Start(filepath.Join(os.TempDir(), "simcaddie-demo-test"))
	if err != nil {
		t.Fatal(err)
	}
	book := phrases.New(config.DefaultWake, phrases.DefaultKeys(), nil, model.Knows)
	rec, err := model.NewRecognizer(rate, book.Grammar)
	if err != nil {
		t.Fatal(err)
	}
	defer rec.Close()

	i := bytes.Index(wav, []byte("data")) + 8
	pcm := make([]int16, (len(wav)-i)/2+rate) // with a second of silence, to finish the last one
	for j := range pcm[:len(pcm)-rate] {
		pcm[j] = int16(binary.LittleEndian.Uint16(wav[i+2*j:])) //nolint:gosec // The same bits, as a signed number.
	}
	n := 0
	for len(pcm) > 0 {
		chunk := min(len(pcm), rate/20)
		words := rec.Push(pcm[:chunk])
		pcm = pcm[chunk:]
		rest, woke := book.AfterWake(words)
		if !woke {
			continue
		}
		cmd, ok := book.Find(phrases.TrimNoise(rest))
		t.Logf("heard %v: %+v", words, cmd)
		if n == len(lines) || len(rest) == 0 {
			t.Fatal("heard something that is not in the demo")
		}
		if !ok || !same(cmd, shown[n]) {
			t.Errorf("%q was heard as %v", lines[n].say, words)
		}
		// The first word after the wake word. The engine lets the wake word itself start too early.
		if at := rest[0].Start; at < lines[n].at || at > lines[n].at+1 {
			t.Errorf("%q is said at %.2f s, and not at %.1f s", lines[n].say, at, lines[n].at)
		}
		n++
	}
	if n != len(lines) {
		t.Errorf("heard %d of %d commands", n, len(lines))
	}
}

func TestVoiceFails(t *testing.T) {
	const key = "secret-key"
	t.Setenv("GEMINI_API_KEY", key)
	for name, answer := range map[string]http.HandlerFunc{
		"refused": func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "no quota for "+r.Header.Get("X-Goog-Api-Key"), http.StatusTooManyRequests)
		},
		"silent": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) },
		"not a sound": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"steps":[{"content":[{"type":"audio","data":"bm90IGEgc291bmQ="}]}]}`))
		},
		"cut off": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write([]byte(`{"steps":`))
		},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(answer)
			defer server.Close()
			dir := t.TempDir()
			out := filepath.Join(dir, "demo.wav")
			err := run(t.Context(), server.URL, filepath.Join(dir, "voice"), out)
			if err == nil {
				t.Fatal("no error")
			}
			if name == "refused" && !strings.Contains(err.Error(), "no quota") {
				t.Errorf("does not say why: %v", err)
			}
			if strings.Contains(err.Error(), key) {
				t.Errorf("shows the key: %v", err)
			}
			if files, _ := os.ReadDir(filepath.Join(dir, "voice")); len(files) > 0 {
				t.Errorf("left %v", files)
			}
			if _, err := os.Stat(out); err == nil {
				t.Error("left a sound file")
			}
		})
	}
}

func TestVoiceNeedsKey(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "")
	err := run(t.Context(), "http://127.0.0.1:0", t.TempDir(), filepath.Join(t.TempDir(), "demo.wav"))
	if err == nil || !strings.Contains(err.Error(), "GEMINI_API_KEY") {
		t.Errorf("got %v", err)
	}
}

func TestVoiceIsKept(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "secret-key")
	asked := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		sound := audio.EncodeWAV([]int16{0, 9000, -9000, 0}, rate)
		_, _ = fmt.Fprintf(w, `{"steps":[{"content":[{"type":"audio","data":%q}]}]}`,
			base64.StdEncoding.EncodeToString(sound))
	}))
	defer server.Close()
	dir := t.TempDir()
	for range 2 {
		if err := run(t.Context(), server.URL, dir, filepath.Join(dir, "demo.out")); err != nil {
			t.Fatal(err)
		}
	}
	if asked != len(lines) {
		t.Errorf("asked Gemini %d times for %d lines", asked, len(lines))
	}
}

// TestOnlySoundIsPlayed is for the label that Gemini puts after the sound. It was a loud hiss.
func TestOnlySoundIsPlayed(t *testing.T) {
	wav := audio.EncodeWAV([]int16{0, 9000, -9000, 0}, rate)
	x, err := decode(append(wav, "C2PA made by Google"...))
	if err != nil {
		t.Fatal(err)
	}
	if len(x) != 4 {
		t.Errorf("got %d samples and not 4", len(x))
	}
}
