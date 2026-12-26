// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build cgo && (linux || darwin)

//nolint:gocritic // cgo turns the import of C into a second import of unsafe.
package speech

/*
// Vosk needs the C++ library. Linked here, it is found wherever the C compiler has it. With Nix that
// is not a folder that dlopen would look in.
#cgo linux LDFLAGS: -ldl -Wl,--no-as-needed -lstdc++
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>

static void (*set_log_level)(int);
static void *(*model_new)(const char *);
static int (*find_word)(void *, const char *);
static void *(*new_grm)(void *, float, const char *);
static void (*set_words)(void *, int);
static int (*accept_s)(void *, const short *, int);
static const char *(*result)(void *);
static void (*rec_free)(void *);

static const char *load(const char *path) {
	void *lib = dlopen(path, RTLD_NOW | RTLD_LOCAL);
	if (!lib) return dlerror();
#define FIND(f, name) if (!(*(void **)&f = dlsym(lib, name))) return "missing " name;
	FIND(set_log_level, "vosk_set_log_level")
	FIND(model_new, "vosk_model_new")
	FIND(find_word, "vosk_model_find_word")
	FIND(new_grm, "vosk_recognizer_new_grm")
	FIND(set_words, "vosk_recognizer_set_words")
	FIND(accept_s, "vosk_recognizer_accept_waveform_s")
	FIND(result, "vosk_recognizer_result")
	FIND(rec_free, "vosk_recognizer_free")
	set_log_level(-1);
	return NULL;
}
static uintptr_t c_model(const char *path) { return (uintptr_t)model_new(path); }
static int c_find(uintptr_t m, const char *w) { return find_word((void *)m, w); }
static uintptr_t c_new(uintptr_t m, float rate, const char *g) {
	void *r = new_grm((void *)m, rate, g);
	if (r) set_words(r, 1);
	return (uintptr_t)r;
}
static int c_accept(uintptr_t r, const short *s, int n) { return accept_s((void *)r, s, n); }
static const char *c_result(uintptr_t r) { return result((void *)r); }
static void c_free(uintptr_t r) { rec_free((void *)r); }
*/
import "C"

import (
	"errors"
	"path/filepath"
	"unsafe"
)

func with(s string, f func(*C.char)) {
	c := C.CString(s)
	defer C.free(unsafe.Pointer(c))
	f(c)
}

func voskLoad(dir string) (err error) {
	with(filepath.Join(dir, engineFile), func(c *C.char) {
		if e := C.load(c); e != nil {
			err = errors.New(C.GoString(e))
		}
	})
	return err
}

func voskModel(path string) (h uintptr) {
	with(path, func(c *C.char) { h = uintptr(C.c_model(c)) })
	return h
}

func voskFindWord(model uintptr, word string) (n int) {
	with(word, func(c *C.char) { n = int(C.c_find(C.uintptr_t(model), c)) })
	return n
}

func voskNew(model uintptr, rate float32, grammar string) (h uintptr) {
	with(grammar, func(c *C.char) { h = uintptr(C.c_new(C.uintptr_t(model), C.float(rate), c)) })
	return h
}

func voskAccept(rec uintptr, samples []int16) int {
	return int(C.c_accept(C.uintptr_t(rec), (*C.short)(&samples[0]), C.int(len(samples))))
}

func voskResult(rec uintptr) string { return C.GoString(C.c_result(C.uintptr_t(rec))) }

func voskFree(rec uintptr) { C.c_free(C.uintptr_t(rec)) }
