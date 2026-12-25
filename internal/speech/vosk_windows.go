// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//nolint:gosec // Calls into Vosk need unsafe pointers, and its int results come back as uintptr.
package speech

import (
	_ "embed"
	"fmt"
	"math"
	"path/filepath"
	"syscall"
	"unsafe"
)

//go:embed windows.zip
var engineZip []byte

var vosk struct {
	setLogLevel, modelNew, findWord, newGrm, setWords, accept, result, free *syscall.Proc
}

func voskLoad(dir string) error {
	// In this order, so each finds the ones it needs already loaded.
	var dll *syscall.DLL
	for _, name := range []string{"libwinpthread-1.dll", "libgcc_s_seh-1.dll", "libstdc++-6.dll", "libvosk.dll"} {
		var err error
		if dll, err = syscall.LoadDLL(filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("load %s: %w", name, err)
		}
	}
	for name, p := range map[string]**syscall.Proc{
		"vosk_set_log_level": &vosk.setLogLevel, "vosk_model_new": &vosk.modelNew,
		"vosk_model_find_word": &vosk.findWord, "vosk_recognizer_new_grm": &vosk.newGrm,
		"vosk_recognizer_set_words": &vosk.setWords, "vosk_recognizer_accept_waveform_s": &vosk.accept,
		"vosk_recognizer_result": &vosk.result, "vosk_recognizer_free": &vosk.free,
	} {
		var err error
		if *p, err = dll.FindProc(name); err != nil {
			return err
		}
	}
	_, _, _ = vosk.setLogLevel.Call(^uintptr(0)) // -1: quiet
	return nil
}

func cString(s string) *byte { return &append([]byte(s), 0)[0] }

func voskModel(path string) uintptr {
	h, _, _ := vosk.modelNew.Call(uintptr(unsafe.Pointer(cString(path))))
	return h
}

func voskFindWord(model uintptr, word string) int {
	n, _, _ := vosk.findWord.Call(model, uintptr(unsafe.Pointer(cString(word))))
	return int(int32(n))
}

func voskNew(model uintptr, rate float32, grammar string) uintptr {
	// On 64-bit Windows, Go also puts the first arguments in the floating point registers,
	// which is where C looks for rate.
	h, _, _ := vosk.newGrm.Call(model, uintptr(math.Float32bits(rate)), uintptr(unsafe.Pointer(cString(grammar))))
	if h != 0 {
		_, _, _ = vosk.setWords.Call(h, 1)
	}
	return h
}

func voskAccept(rec uintptr, samples []int16) int {
	n, _, _ := vosk.accept.Call(rec, uintptr(unsafe.Pointer(&samples[0])), uintptr(len(samples)))
	return int(int32(n))
}

func voskResult(rec uintptr) string {
	r, _, _ := vosk.result.Call(rec)
	if r == 0 {
		return "{}"
	}
	// The text belongs to the engine and stays put until the next call.
	p := *(**byte)(unsafe.Pointer(&r))
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

func voskFree(rec uintptr) { _, _, _ = vosk.free.Call(rec) }
