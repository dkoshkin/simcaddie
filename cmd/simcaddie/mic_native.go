// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build windows || darwin

package main

import (
	"github.com/dkoshkin/simcaddie/internal/app"
	"github.com/dkoshkin/simcaddie/internal/audio"
)

func microphone() app.Microphone { return audio.Mic{} }

func speakers() func() []string { return audio.Speakers }
