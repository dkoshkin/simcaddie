// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build !windows && !darwin

package audio

// playWAV only makes a sound on Windows and Mac.
func playWAV([]byte) error { return nil }
