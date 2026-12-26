// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build !windows && !darwin

package desktop

import (
	"context"
)

// RunTray only shows an icon on Windows and Mac. Elsewhere it waits until the app stops.
func RunTray(ctx context.Context, _ Tray) { <-ctx.Done() }
