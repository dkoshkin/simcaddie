// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Command demo makes the sound of the website's demo, with a synthetic voice from Gemini:
//
//	GEMINI_API_KEY=... go run ./hack/demo
//
// It keeps each spoken command in .demo, and only asks Gemini for the ones that are missing. Delete one to
// have it spoken again.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dkoshkin/simcaddie/internal/audio"
)

const (
	gemini = "https://generativelanguage.googleapis.com/v1beta/interactions"
	model  = "gemini-3.8-flash-tts"
	voice  = "Puck"

	rate    = 24000 // what Gemini returns
	seconds = 10.2  // of the sound; the page goes on a little longer
	hitAt   = 6.1   // seconds
)

// line is one command in the demo. The page has the same words and times, and a test compares them.
type line struct {
	file, say string
	style     string  // how it is said
	at        float64 // seconds
}

const relaxed = "a relaxed golfer talking to a golf simulator, friendly, clear, at a normal pace"

var lines = []line{
	{"club", "Hey, use seven iron", relaxed, 0.8},
	{"aim", "Hey, aim left", relaxed, 3.4},
	{
		"mulligan", "Hey, take a mulligan",
		"a golfer who just hit the ball into the water, disappointed and deflated, with a sigh in the voice, but clear",
		7.9,
	},
}

func main() {
	log.SetFlags(0)
	if err := run(context.Background(), gemini, ".demo", "site/public/demo.wav"); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, url, dir, out string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	mix := make([]float64, seconds*rate)
	add(mix, strike(), hitAt)
	for _, l := range lines {
		path := filepath.Join(dir, l.file+".wav")
		wav, err := os.ReadFile(path) //nolint:gosec // The names are the ones above.
		missing := errors.Is(err, os.ErrNotExist)
		if missing {
			wav, err = speak(ctx, url, os.Getenv("GEMINI_API_KEY"), l)
		}
		if err != nil {
			return err
		}
		x, err := decode(wav)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if missing {
			if err := os.WriteFile(path, wav, 0o600); err != nil { //nolint:gosec // The names are the ones above.
				return err
			}
		}
		x = trim(x)
		log.Printf("%-9s %.2f to %.2f s", l.file, l.at, l.at+float64(len(x))/rate)
		add(mix, x, l.at)
	}
	pcm := make([]int16, len(mix))
	for i, v := range mix {
		pcm[i] = int16(max(-1, min(1, v)) * 32767)
	}
	return os.WriteFile(out, audio.EncodeWAV(pcm, rate), 0o644) //nolint:gosec // It is published.
}

// speak has Gemini say a line, and returns a WAV file.
func speak(ctx context.Context, url, key string, l line) ([]byte, error) {
	if key == "" {
		return nil, errors.New("set GEMINI_API_KEY to make the voice")
	}
	body, err := speechRequest(l)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", key)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ask Gemini: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("read Gemini's answer: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		why := strings.ReplaceAll(string(b), key, "[key]")
		return nil, fmt.Errorf("gemini refused %q: %s: %s", l.say, res.Status, why)
	}
	wav, err := findAudio(b)
	if err != nil {
		return nil, err
	}
	if wav == nil {
		return nil, fmt.Errorf("gemini sent no audio for %q", l.say)
	}
	return wav, nil
}

// speechRequest asks for a line in JSON.
func speechRequest(l line) ([]byte, error) {
	text := strings.Replace(l.say, "Hey, ", "Hey, <short pause> ", 1) // or it runs into the command
	type obj = map[string]any
	const kind = "type"
	return json.Marshal(obj{
		"model": model,
		"input": []obj{{kind: "user_input", "content": []obj{{
			kind: "text", "text": text,
			"annotations": []obj{{kind: "speech_metadata", "style": l.style}},
		}}}},
		"response_format":   obj{kind: "audio"},
		"generation_config": obj{"speech_config": []obj{{"voice": voice}}},
	})
}

// findAudio gives the sound in Gemini's answer, or nil when it has none.
func findAudio(data []byte) ([]byte, error) {
	var answer struct {
		Steps []struct {
			Content []struct {
				Type, Data string
			}
		}
	}
	if err := json.Unmarshal(data, &answer); err != nil {
		return nil, fmt.Errorf("read Gemini's answer: %w", err)
	}
	for _, s := range answer.Steps {
		for _, c := range s.Content {
			if c.Type == "audio" {
				return base64.StdEncoding.DecodeString(c.Data)
			}
		}
	}
	return nil, nil
}

// decode reads a 16-bit mono WAV file, as loud as it can be without distorting.
func decode(wav []byte) ([]float64, error) {
	i := bytes.Index(wav, []byte("data"))
	if len(wav) < 44 || i < 0 || len(wav) < i+8 {
		return nil, errors.New("not a WAV file")
	}
	if got := binary.LittleEndian.Uint32(wav[24:]); got != rate {
		return nil, fmt.Errorf("the sample rate is %d and not %d", got, rate)
	}
	// Gemini puts a label after the sound, which is a loud hiss when it is played.
	size := int(binary.LittleEndian.Uint32(wav[i+4:]))
	wav = wav[i+8:]
	wav = wav[:min(size, len(wav))]
	x, peak := make([]float64, len(wav)/2), 1.0
	for i := range x {
		v := int16(binary.LittleEndian.Uint16(wav[2*i:])) //nolint:gosec // The same bits, as a signed number.
		x[i] = float64(v)
		peak = max(peak, math.Abs(x[i]))
	}
	for i := range x {
		x[i] *= 0.8 / peak
	}
	return x, nil
}

// trim drops the silence at both ends, so that the times above are when the voice is heard.
func trim(x []float64) []float64 {
	const quiet, margin = 0.02, rate / 50
	first, last := len(x), 0
	for i, v := range x {
		if math.Abs(v) > quiet {
			first, last = min(first, i), i
		}
	}
	if first > last {
		return nil
	}
	return x[max(0, first-margin):min(len(x), last+margin)]
}

// strike is a club hitting a ball: a click, and a short low thump.
func strike() []float64 {
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // The noise has to be the same on every run.
	x := make([]float64, rate/4)
	for i := range x {
		t := float64(i) / rate
		click := (0.5*r.NormFloat64()*0.5 + 0.5*math.Sin(2*math.Pi*2100*t)) * math.Exp(-t*160)
		thump := math.Sin(2*math.Pi*170*t) * math.Exp(-t*40)
		x[i] = 0.65*click + 0.35*thump
	}
	return x
}

func add(mix, x []float64, at float64) {
	from := int(at * rate)
	for i, v := range x {
		if from+i < len(mix) {
			mix[from+i] += v
		}
	}
}
