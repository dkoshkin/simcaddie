// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"log"
	"os"

	"github.com/dkoshkin/simcaddie/internal/app"
	"github.com/dkoshkin/simcaddie/internal/desktop"
)

func startup() app.Startup {
	exe, err := os.Executable()
	if err != nil {
		log.Printf("start with Windows: %v", err)
		return nil
	}
	return desktop.NewStartup(desktop.RunKey, exe)
}
