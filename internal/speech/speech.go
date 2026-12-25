// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package speech

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

//go:embed model.zip
var modelZip []byte

const speechVersion = "vosk-0.3.45-small-en-us-0.15"

// Recognizer turns audio into words from one phrasebook.
type Recognizer struct{ handle uintptr }

func newRecognizer(model uintptr, rate int, grammar string) (*Recognizer, error) {
	h := voskNew(model, float32(rate), grammar)
	if h == 0 {
		return nil, fmt.Errorf("the speech engine did not accept the phrases")
	}
	return &Recognizer{h}, nil
}

func (r *Recognizer) Close() { voskFree(r.handle) }

// Push returns the words of a sentence once it has ended.
func (r *Recognizer) Push(samples []int16) []phrases.Word {
	if len(samples) == 0 || voskAccept(r.handle, samples) != 1 {
		return nil
	}
	return parseWords(voskResult(r.handle))
}

func parseWords(text string) []phrases.Word {
	var out struct {
		Result []phrases.Word `json:"result"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		log.Printf("speech: %v", err)
	}
	return out.Result
}

// startSpeech unpacks the engine once and loads the model.
func startSpeech(cache string) (model uintptr, err error) {
	dir := filepath.Join(cache, speechVersion)
	done := filepath.Join(dir, "complete")
	if _, err := os.Stat(done); err != nil {
		if err := os.RemoveAll(dir); err != nil {
			return 0, err
		}
		if err := unpack(modelZip, filepath.Join(dir, "model")); err != nil {
			return 0, err
		}
		if err := unpack(engineZip, filepath.Join(dir, "engine")); err != nil {
			return 0, err
		}
		if err := os.WriteFile(done, nil, 0o600); err != nil {
			return 0, err
		}
	}
	if err := voskLoad(filepath.Join(dir, "engine")); err != nil {
		return 0, err
	}
	// The engine cannot open folders whose names have letters outside the Windows code
	// page (a user name, say), so it gets a relative path.
	if err := os.Chdir(dir); err != nil {
		return 0, err
	}
	if model = voskModel("model"); model == 0 {
		return 0, fmt.Errorf("the speech model in %s did not load", dir)
	}
	return model, nil
}

func unpack(data []byte, dir string) error {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	for _, f := range z.File {
		if !filepath.IsLocal(f.Name) {
			return fmt.Errorf("bad path %q", f.Name)
		}
		path := filepath.Join(dir, f.Name)
		if f.FileInfo().IsDir() {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := unpackFile(f, path); err != nil {
			return err
		}
	}
	return nil
}

func unpackFile(f *zip.File, path string) error {
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}
