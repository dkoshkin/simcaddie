// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build !cgo && !windows

package speech

import "errors"

func voskLoad(string) error {
	return errors.New("on Mac and Linux, build with cgo (install a C compiler)")
}
func voskModel(string) uintptr                 { return 0 }
func voskFindWord(uintptr, string) int         { return -1 }
func voskNew(uintptr, float32, string) uintptr { return 0 }
func voskAccept(uintptr, []int16) int          { return 0 }
func voskResult(uintptr) string                { return "{}" }
func voskFree(uintptr)                         {}
