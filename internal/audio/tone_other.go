// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package audio

// PlayTone only makes a sound on Windows.
func PlayTone(bool) {}
