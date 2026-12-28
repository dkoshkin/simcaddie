// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/dkoshkin/simcaddie/test/fakes"
	"github.com/dkoshkin/simcaddie/test/helpers"
)

// reportTo makes a copy of these tests act as the program that is started after an update.
const reportTo, reportAddr = "RESTART_TEST_REPORT", "RESTART_TEST_ADDR"

const background = "-background"

type report struct {
	Args      []string
	Dir       string
	AddrInUse bool
}

func TestMain(m *testing.M) {
	path := os.Getenv(reportTo)
	if path == "" {
		os.Exit(m.Run())
	}
	r := report{Args: os.Args[1:]}
	r.Dir, _ = os.Getwd()
	if l, err := new(net.ListenConfig).Listen(context.Background(), "tcp", os.Getenv(reportAddr)); err != nil {
		r.AddrInUse = true
	} else {
		_ = l.Close()
	}
	data, _ := json.Marshal(r) // this type always encodes
	//nolint:gosec // The test below chose the path.
	if err := errors.Join(os.WriteFile(path+".part", data, 0o600), os.Rename(path+".part", path)); err != nil {
		panic(err)
	}
}

func TestRestart(t *testing.T) {
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	program := helpers.ThisProgram(t)
	ownHome(t) // one for all of them, because unpacking the speech engine is slow
	options := []string{"-data", "data"}
	inBackground := append([]string{background}, options...)
	for name, x := range map[string]struct {
		file       []byte // what the update put in place
		background bool
		options    []string
		want       []string
	}{
		"starts": {program, false, options, inBackground},
		"was in the background": {
			program, true, inBackground, inBackground,
		},
		"cannot start": {[]byte("not a program"), true, []string{background}, []string{background}},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Chdir(here) // starting the speech engine changes folder, and this puts it back
			s := &settings{
				addr: helpers.FreeAddr(t), game: helpers.FreeAddr(t), dir: home, background: true,
				updates: fakes.NewUpdates(fakes.NewRelease(), nil),
			}
			result := filepath.Join(home, "report")
			t.Setenv(reportTo, result)
			t.Setenv(reportAddr, s.addr)
			s.exe = filepath.Join(home, "simcaddie.exe")
			put := func(data []byte) error { return os.WriteFile(s.exe, data, 0o700) } //nolint:gosec // A program.
			if err := put(x.file); err != nil {
				t.Fatal(err)
			}
			fake := &fakes.Installer{OnUndo: func() error { return put(program) }}
			s.installer = fake

			ended := make(chan error, 1)
			go func() {
				if x.background {
					ended <- runAgain(t.Context(), s, x.options)
					return
				}
				updated, err := serve(t.Context(), s)
				if !updated {
					err = errors.Join(err, errors.New("ended without the update"))
				}
				s.background = false // only now, so that the test opens no page
				ended <- errors.Join(err, startAgain(s, here, x.options))
			}()
			waitForSpeech(t, "http://"+s.addr+"/api/events") // or it could still be unpacking when the test ends
			clickInstall(t, "http://"+s.addr)
			select {
			case err := <-ended:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(time.Minute):
				t.Fatal("did not close")
			}
			got := waitForReport(t, result)
			if !slices.Equal(got.Args, x.want) || got.AddrInUse || got.Dir != here {
				t.Errorf("started with %+v, want %q in %s", got, x.want, here)
			}
			did := fake.Did()
			if !slices.Contains(did, fakes.DeletedTemp) {
				t.Error("did not delete an old download when it started")
			}
			if undone := slices.Contains(did, fakes.Undone); undone != (name == "cannot start") {
				t.Errorf("put the old program back: %v", undone)
			}
		})
	}
}

// waitForReport reads what the program that was started says about itself.
func waitForReport(t *testing.T, path string) (r report) {
	t.Helper()
	helpers.Until(t, 20*time.Second, "the program started", func() bool {
		data, err := os.ReadFile(path) //nolint:gosec // Made by this test.
		if err != nil {
			return false
		}
		if err := json.Unmarshal(data, &r); err != nil {
			t.Fatal(err)
		}
		return true
	})
	return r
}

// clickInstall asks for the update as soon as it is offered.
func clickInstall(t *testing.T, url string) {
	t.Helper()
	helpers.Until(t, time.Minute, "the update was offered", func() bool {
		req, err := http.NewRequestWithContext(
			t.Context(), http.MethodPost, url+"/api/do", bytes.NewReader([]byte(`{"do": "install"}`)),
		)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusNoContent
	})
}
