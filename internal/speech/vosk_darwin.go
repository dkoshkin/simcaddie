// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package speech

import (
	_ "embed"
	"fmt"
	"path/filepath"

	"github.com/ebitengine/purego"
)

//go:embed darwin.zip
var engineZip []byte

var vosk struct {
	setLogLevel func(level int32)
	modelNew    func(path string) uintptr
	findWord    func(model uintptr, word string) int32
	newGrm      func(model uintptr, rate float32, grammar string) uintptr
	setWords    func(rec uintptr, on int32)
	accept      func(rec uintptr, samples *int16, n int32) int32
	result      func(rec uintptr) string
	free        func(rec uintptr)
}

// voskLoad uses purego rather than cgo, so that the Mac build needs no C compiler or Apple SDK.
func voskLoad(dir string) error {
	lib, err := purego.Dlopen(filepath.Join(dir, "libvosk.dylib"), purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	for name, f := range map[string]any{
		"vosk_set_log_level": &vosk.setLogLevel, "vosk_model_new": &vosk.modelNew,
		"vosk_model_find_word": &vosk.findWord, "vosk_recognizer_new_grm": &vosk.newGrm,
		"vosk_recognizer_set_words": &vosk.setWords, "vosk_recognizer_accept_waveform_s": &vosk.accept,
		"vosk_recognizer_result": &vosk.result, "vosk_recognizer_free": &vosk.free,
	} {
		symbol, err := purego.Dlsym(lib, name)
		if err != nil {
			return fmt.Errorf("find %s: %w", name, err)
		}
		purego.RegisterFunc(f, symbol)
	}
	vosk.setLogLevel(-1) // quiet
	return nil
}

func voskModel(path string) uintptr { return vosk.modelNew(path) }

func voskFindWord(model uintptr, word string) int { return int(vosk.findWord(model, word)) }

func voskNew(model uintptr, rate float32, grammar string) uintptr {
	h := vosk.newGrm(model, rate, grammar)
	if h != 0 {
		vosk.setWords(h, 1)
	}
	return h
}

func voskAccept(rec uintptr, samples []int16) int {
	return int(vosk.accept(rec, &samples[0], int32(len(samples)))) //nolint:gosec // Audio comes in short pieces.
}

func voskResult(rec uintptr) string { return vosk.result(rec) }

func voskFree(rec uintptr) { vosk.free(rec) }
