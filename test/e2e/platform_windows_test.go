//go:build e2e

// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package e2e

import (
	"context"
	"os"
	"os/exec"
	"syscall"

	"github.com/dkoshkin/simcaddie/internal/winapi"
)

// keyProblem is why a key cannot be pressed: the fake game has no window.
const keyProblem = "I cannot find Pureplay's window"

const ctrlBreak = 1

// separate lets interrupt reach only the app, and not these tests too.
func separate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

// interrupt asks the app to stop. Windows has no signals, but Go treats Ctrl+Break as one.
func interrupt(app *os.Process) error {
	send := winapi.SystemDLL("kernel32.dll").NewProc("GenerateConsoleCtrlEvent")
	if ok, _, err := send.Call(ctrlBreak, uintptr(app.Pid)); ok == 0 {
		return err
	}
	return nil
}

// speech is a command that speaks text into a WAV file, with Windows' own voice.
func speech(ctx context.Context, text, path string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", `
		$ErrorActionPreference = 'Stop'
		Add-Type -AssemblyName System.Speech
		$format = New-Object System.Speech.AudioFormat.SpeechAudioFormatInfo(16000, 'Sixteen', 'Mono')
		$voice = New-Object System.Speech.Synthesis.SpeechSynthesizer
		$voice.SetOutputToWaveFile($env:SAY_PATH, $format)
		$voice.Speak($env:SAY_TEXT)
		$voice.Dispose()`)
	cmd.Env = append(os.Environ(), "SAY_PATH="+path, "SAY_TEXT="+text)
	return cmd
}
