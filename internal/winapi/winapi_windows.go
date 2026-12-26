// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package winapi is for calling Windows.
package winapi

import (
	"os"
	"path/filepath"
	"syscall"
)

// SystemDLL is one of Windows' own libraries. It never loads one from another folder.
func SystemDLL(name string) *syscall.LazyDLL {
	return syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", name))
}
