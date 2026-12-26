// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package main

import (
	"github.com/dkoshkin/simcaddie/internal/app"
)

func startup() app.Startup { return nil }
