// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package macapi is for calling macOS and other libraries on a Mac. It uses purego rather than cgo, so that
// the Mac build needs no C compiler or Apple SDK.
package macapi

import (
	"fmt"

	"github.com/ebitengine/purego"
)

// Framework loads one of Apple's frameworks.
func Framework(name string) (lib uintptr, err error) {
	path := "/System/Library/Frameworks/" + name + ".framework/" + name
	return purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
}

// Bind points each function at the symbol it is listed under. The functions are pointers to func variables.
func Bind(lib uintptr, funcs map[string]any) error {
	for symbol, f := range funcs {
		address, err := purego.Dlsym(lib, symbol)
		if err != nil {
			return fmt.Errorf("find %s: %w", symbol, err)
		}
		purego.RegisterFunc(f, address)
	}
	return nil
}
