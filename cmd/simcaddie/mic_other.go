// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build !windows && !darwin

package main

import (
	"github.com/dkoshkin/simcaddie/internal/app"
)

// microphone is nil, because the web page supplies the audio.
func microphone() app.Microphone { return nil }

// speakers is nil, because there are no sounds.
func speakers() func() []string { return nil }
