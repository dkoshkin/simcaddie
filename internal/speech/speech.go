// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package speech turns audio into words with Vosk. The engine and its model are embedded.
package speech

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/dkoshkin/simcaddie/internal/phrases"
)

//go:embed model.zip
var modelZip []byte

// speechVersion names the cache folder, so change it whenever one of the zip files changes.
const speechVersion = "vosk-0.3.45-small-en-us-0.15"

// The folders in the cache folder.
const (
	modelDir  = "model"
	engineDir = "engine"
)

// Model is the loaded speech model.
type Model struct{ handle uintptr }

// Knows is whether the model has a word. It cannot recognize one that it does not have.
func (m *Model) Knows(word string) bool { return voskFindWord(m.handle, word) >= 0 }

// Recognizer turns audio into words from one phrasebook. Use it from one goroutine at a time.
type Recognizer struct{ handle uintptr }

// NewRecognizer makes one for a sample rate and a phrasebook's grammar.
func (m *Model) NewRecognizer(rate int, grammar string) (*Recognizer, error) {
	h := voskNew(m.handle, float32(rate), grammar)
	if h == 0 {
		return nil, errors.New("the speech engine did not accept the phrases")
	}
	return &Recognizer{h}, nil
}

// Close frees the engine's memory. The recognizer cannot be used after it.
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

// Start unpacks the engine into the cache folder once, and loads the model. It changes the
// current folder.
func Start(cache string) (*Model, error) {
	dir := filepath.Join(cache, speechVersion)
	if err := unpackOnce(dir); err != nil {
		return nil, err
	}
	if err := voskLoad(filepath.Join(dir, engineDir)); err != nil {
		return nil, err
	}
	// The engine cannot open folders whose names have letters outside the Windows code
	// page (a user name, say), so it gets a relative path.
	if err := os.Chdir(dir); err != nil {
		return nil, err
	}
	model := voskModel(modelDir)
	if model == 0 {
		return nil, fmt.Errorf("the speech model in %s did not load", dir)
	}
	return &Model{model}, nil
}

// unpackOnce starts over when the app was closed before it was done.
func unpackOnce(dir string) error {
	done := filepath.Join(dir, "complete")
	if _, err := os.Stat(done); err == nil {
		return nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := unpack(modelZip, filepath.Join(dir, modelDir)); err != nil {
		return err
	}
	if err := unpack(engineZip, filepath.Join(dir, engineDir)); err != nil {
		return err
	}
	return os.WriteFile(done, nil, 0o600)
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
		path := filepath.Join(dir, f.Name) //nolint:gosec // IsLocal has just checked it.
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
	defer func() { _ = in.Close() }()
	//nolint:gosec // The path is in the cache folder, and libraries have to be executable.
	out, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in) //nolint:gosec // The zip files are our own.
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}
