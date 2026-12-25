// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package keys

import (
	"errors"
)

// Press only works on Windows.
func Press(string) error { return errors.New("keys can only be pressed on the Windows PC") }
