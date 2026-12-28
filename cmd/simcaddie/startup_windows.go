// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"github.com/dkoshkin/simcaddie/internal/app"
	"github.com/dkoshkin/simcaddie/internal/desktop"
)

func startup(exe string) app.Startup {
	if exe == "" {
		return nil
	}
	return desktop.NewStartup(desktop.RunKey, exe)
}
