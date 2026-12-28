// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package audio

import (
	"errors"
	"fmt"
	"slices"
)

// device is a microphone or a speaker.
type device struct {
	id   uint32 // what the system calls it now, which can change when something is plugged in
	uid  string // what a Mac always calls it; empty on other systems
	name string
}

// deviceNames is never nil, because the page needs a list.
func deviceNames(devices []device) []string {
	names := make([]string, len(devices))
	for i, d := range devices {
		names[i] = d.name
	}
	return names
}

func findDevice(devices []device, name string) (device, error) {
	i := slices.IndexFunc(devices, func(d device) bool { return d.name == name })
	if i < 0 {
		return device{}, notFound(name)
	}
	return devices[i], nil
}

// notFound is for a device that is not there. Without a name it is the default microphone.
func notFound(name string) error {
	if name == "" {
		return errors.New("No microphone found") //nolint:staticcheck // The page shows it as it is.
	}
	return fmt.Errorf("%s is unplugged", name)
}
