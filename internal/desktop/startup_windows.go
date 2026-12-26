// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

// RunKey is where Windows keeps the programs it starts for this user.
const RunKey RegistryKey = `Software\Microsoft\Windows\CurrentVersion\Run`

// RegistryKey is a StartupList in this user's part of the registry.
type RegistryKey string

// Get reads the value itself, because reg.exe can garble a path that is not in English.
func (k RegistryKey) Get(name string) (string, error) {
	path, err := syscall.UTF16PtrFromString(string(k))
	if err != nil {
		return "", err
	}
	value, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return "", err
	}
	var key syscall.Handle
	err = syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, path, 0, syscall.KEY_READ, &key)
	if errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read the registry: %w", err)
	}
	defer func() { _ = syscall.RegCloseKey(key) }()
	var data [32 << 10]uint16 // longer than any command
	size := uint32(unsafe.Sizeof(data))
	//nolint:gosec // Windows wants bytes.
	err = syscall.RegQueryValueEx(key, value, nil, nil, (*byte)(unsafe.Pointer(&data[0])), &size)
	if errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read the registry: %w", err)
	}
	return syscall.UTF16ToString(data[:]), nil
}

// Set adds or replaces an entry.
func (k RegistryKey) Set(name, command string) error {
	return reg("add", `HKCU\`+string(k), "/v", name, "/t", "REG_SZ", "/d", command, "/f")
}

// Delete removes an entry.
func (k RegistryKey) Delete(name string) error {
	return reg("delete", `HKCU\`+string(k), "/v", name, "/f")
}

// reg runs Windows' own registry tool.
func reg(args ...string) error {
	//nolint:gosec // Only called with the arguments above.
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "reg.exe"), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("Windows did not change the registry: %w", err) //nolint:staticcheck // It is a name.
	}
	return nil
}
