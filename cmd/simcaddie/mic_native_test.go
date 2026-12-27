// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build windows || darwin

package main

import (
	"testing"
)

func TestHasSpeakers(t *testing.T) {
	if speakers() == nil {
		t.Error("the output device cannot be chosen")
	}
}

func TestHasMicrophone(t *testing.T) {
	if microphone() == nil {
		t.Error("only the web page can be used as a microphone")
	}
}
