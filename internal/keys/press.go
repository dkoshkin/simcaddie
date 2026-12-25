// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package keys

import "errors"

// Press sends a shortcut to Pureplay, and never to any other window.
func Press(string) error {
	// TODO: Port the Windows key presses.
	return errors.New("keys can only be pressed on the Windows PC")
}
