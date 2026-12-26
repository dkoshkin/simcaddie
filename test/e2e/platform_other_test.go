//go:build e2e && !windows

// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"os"
	"os/exec"
)

// keyProblem is why a key cannot be pressed.
const keyProblem = "Keys can only be pressed on the Windows PC"

func separate(*exec.Cmd) {}

// interrupt asks the app to stop, as Ctrl+C does.
func interrupt(app *os.Process) error { return app.Signal(os.Interrupt) }

// speech is a command that speaks text into a WAV file. Devbox provides flite.
func speech(ctx context.Context, text, path string) *exec.Cmd {
	//nolint:gosec // The text comes from these tests.
	return exec.CommandContext(ctx, "flite", "-voice", "slt", "-t", text, "-o", path)
}
