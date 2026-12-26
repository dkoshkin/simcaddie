// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"errors"
	"maps"
	"testing"

	"github.com/dkoshkin/simcaddie/internal/config"
)

const (
	exe   = `C:\Golf\simcaddie.exe`
	entry = `"C:\Golf\simcaddie.exe" -background`
	moved = `"C:\Downloads\simcaddie.exe" -background`
)

type fakeList struct {
	entries map[string]string
	changes int
	err     error
}

func (l *fakeList) Get(name string) (string, error) { return l.entries[name], l.err }

func (l *fakeList) Set(name, command string) error {
	l.changes++
	l.entries[name] = command
	return nil
}

func (l *fakeList) Delete(name string) error {
	if l.entries[name] == "" {
		return errors.New("no such entry")
	}
	l.changes++
	delete(l.entries, name)
	return nil
}

func TestStartupPath(t *testing.T) {
	const name, oldName = config.Name, config.OldName
	for what, x := range map[string]struct {
		before, after map[string]string
		changes       int
	}{
		"never on":        {map[string]string{}, map[string]string{}, 0},
		"already right":   {map[string]string{name: entry}, map[string]string{name: entry}, 0},
		"moved":           {map[string]string{name: moved}, map[string]string{name: entry}, 1},
		"old name":        {map[string]string{oldName: moved}, map[string]string{name: entry}, 2},
		"both names":      {map[string]string{oldName: moved, name: entry}, map[string]string{name: entry}, 1},
		"another program": {map[string]string{"Pureplay": "x"}, map[string]string{"Pureplay": "x"}, 0},
	} {
		list := &fakeList{entries: x.before}
		if err := NewStartup(list, exe).Refresh(); err != nil {
			t.Errorf("%s: %v", what, err)
		}
		if !maps.Equal(list.entries, x.after) || list.changes != x.changes {
			t.Errorf("%s: %d changes, to %q", what, list.changes, list.entries)
		}
	}
	list := &fakeList{entries: map[string]string{name: moved}, err: errors.New("access is denied")}
	if err := NewStartup(list, exe).Refresh(); err == nil || list.changes != 0 {
		t.Errorf("changed what it could not read: %v", err)
	}
}

func TestStartupOnOff(t *testing.T) {
	list := &fakeList{entries: map[string]string{}}
	testStartup(t, list)
	if len(list.entries) != 0 {
		t.Errorf("left %q", list.entries)
	}
}

func testStartup(t *testing.T, list StartupList) {
	t.Helper()
	s := NewStartup(list, exe)
	for _, want := range []bool{false, true, true, false} {
		if err := s.Set(want); err != nil {
			t.Fatal(err)
		}
		if on, err := s.On(); err != nil || on != want {
			t.Errorf("got %v, %v, want %v", on, err, want)
		}
		command, err := list.Get(config.Name)
		if err != nil || (command == entry) != want {
			t.Errorf("%v: the entry is %q, %v", want, command, err)
		}
	}
}
