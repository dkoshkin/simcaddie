// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package update

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// says makes a copy of these tests act as a new version of the program.
const says = "UPDATE_TEST_SAYS"

const hangs = "hang"

func TestMain(m *testing.M) {
	switch answer := os.Getenv(says); answer {
	case "":
		os.Exit(m.Run())
	case "crash":
		os.Exit(3)
	case hangs:
		time.Sleep(time.Minute)
	default:
		if len(os.Args) == 2 && os.Args[1] == "-version" {
			fmt.Println(answer)
		}
	}
}

const old = "the old program"

// testInstaller is for a program in a folder of its own, which does not count as the temporary one.
func testInstaller(t *testing.T) *Installer {
	t.Helper()
	i := NewInstaller(filepath.Join(t.TempDir(), "My Caddie.exe"))
	i.tempDir = t.TempDir()
	write(t, i.exe, old)
	return i
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// newProgram is these tests, which can run on every system.
func newProgram(t *testing.T) []byte {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path) //nolint:gosec // This test.
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// offer is a release with this file, served by answer.
func offer(t *testing.T, file []byte, answer http.HandlerFunc) *Release {
	t.Helper()
	server := httptest.NewServer(answer)
	t.Cleanup(server.Close)
	hash := sha256.Sum256(file)
	return &Release{Version: latest, file: server.URL, size: int64(len(file)), sha256: hex.EncodeToString(hash[:])}
}

func serve(file []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(file) }
}

// has checks that these are the only files in the folder of the program.
func has(t *testing.T, i *Installer, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(i.exe))
	if err != nil {
		t.Fatal(err)
	}
	names, wanted := make([]string, len(entries)), make([]string, len(want))
	for n, e := range entries {
		names[n] = e.Name()
	}
	for n, path := range want {
		wanted[n] = filepath.Base(path)
	}
	slices.Sort(wanted)
	if !slices.Equal(names, wanted) {
		t.Errorf("the folder has %q, want %q", names, wanted)
	}
}

func contains(t *testing.T, path string, want []byte) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, want) { //nolint:gosec // Made by this test.
		t.Errorf("%s has %d other bytes, %v", filepath.Base(path), len(got), err)
	}
}

func TestInstall(t *testing.T) {
	t.Setenv(says, latest)
	i, program := testInstaller(t), newProgram(t)
	release := offer(t, program, serve(program))
	var progress []int
	if err := i.Download(t.Context(), release, func(p int) { progress = append(progress, p) }); err != nil {
		t.Fatal(err)
	}
	contains(t, i.exe, []byte(old)) // until it is replaced
	if !slices.IsSorted(progress) || len(progress) == 0 || progress[len(progress)-1] != 100 {
		t.Errorf("progress was %v", progress)
	}
	if err := i.Replace(); err != nil {
		t.Fatal(err)
	}
	contains(t, i.exe, program)
	contains(t, i.backup, []byte(old))
	has(t, i, i.exe, i.backup)

	if err := i.Undo(); err != nil {
		t.Fatal(err)
	}
	contains(t, i.exe, []byte(old))
	has(t, i, i.exe)
}

func TestBadDownload(t *testing.T) {
	t.Setenv(says, latest) // so that only the checks before running it can fail
	good := newProgram(t)
	for name, x := range map[string]struct {
		answer http.HandlerFunc
		size   int64 // that GitHub lists, or 0 for the right one
		want   error
	}{
		"refused": {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }, 0, errUnfinished},
		"stops": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", fmt.Sprint(len(good)))
			_, _ = w.Write(good[:1000])
		}, 0, errUnfinished},
		"stalls": {func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write(good[:1000])
			_ = http.NewResponseController(w).Flush()
			<-r.Context().Done()
		}, 0, errUnfinished},
		"never answers": {func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }, 0, errUnfinished},
		"too short":     {serve(good[1:]), 0, errDamaged},
		"too long":      {serve(append(slices.Clone(good), 0)), 0, errDamaged},
		"other bytes":   {serve(append([]byte{good[0] + 1}, good[1:]...)), 0, errDamaged},
		"over the limit": {
			func(http.ResponseWriter, *http.Request) { t.Error("asked for it") }, maxDownload + 1, errDamaged,
		},
		"no size": {func(http.ResponseWriter, *http.Request) { t.Error("asked for it") }, -1, errDamaged},
	} {
		t.Run(name, func(t *testing.T) {
			i := testInstaller(t)
			i.stallAfter = 300 * time.Millisecond
			release := offer(t, good, x.answer)
			if x.size != 0 {
				release.size = x.size
			}
			if err := i.Download(t.Context(), release, func(int) {}); !errors.Is(err, x.want) {
				t.Errorf("got %v, want %v", err, x.want)
			}
			contains(t, i.exe, []byte(old))
			has(t, i, i.exe)
		})
	}
}

// TestSlowDownload takes longer than a stall, but something keeps arriving.
func TestSlowDownload(t *testing.T) {
	t.Setenv(says, latest)
	i, program := testInstaller(t), newProgram(t)
	i.stallAfter = 400 * time.Millisecond
	release := offer(t, program, func(w http.ResponseWriter, _ *http.Request) {
		for n := range 8 {
			_, _ = w.Write(program[n*len(program)/8 : (n+1)*len(program)/8])
			_ = http.NewResponseController(w).Flush()
			time.Sleep(100 * time.Millisecond)
		}
	})
	if err := i.Download(t.Context(), release, func(int) {}); err != nil {
		t.Error(err)
	}
}

func TestQuitDuringDownload(t *testing.T) {
	i := testInstaller(t)
	ctx, quit := context.WithCancel(t.Context())
	release := offer(t, []byte(old), func(_ http.ResponseWriter, r *http.Request) { quit(); <-r.Context().Done() })
	if err := i.Download(ctx, release, func(int) {}); !errors.Is(err, errUnfinished) {
		t.Errorf("got %v", err)
	}
	has(t, i, i.exe)
}

func TestNewProgramDoesNotRun(t *testing.T) {
	program := newProgram(t)
	for name, x := range map[string]struct {
		says string
		file []byte
	}{
		"fails": {"crash", program}, "hangs": {hangs, program}, "another version": {"0.1.9", program},
		"not a program": {latest, []byte("not a program")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(says, x.says)
			i := testInstaller(t)
			if x.says == hangs {
				i.tryFor = 500 * time.Millisecond
			}
			if err := i.Download(
				t.Context(),
				offer(t, x.file, serve(x.file)),
				func(int) {},
			); !errors.Is(
				err,
				errStart,
			) {
				t.Errorf("got %v", err)
			}
			contains(t, i.exe, []byte(old))
			has(t, i, i.exe)
		})
	}
}

// blocked is a path where no file can be put, because a folder with something in it has the name.
func blocked(t *testing.T, path string) {
	t.Helper()
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(path, "x"), "")
}

func TestInstallFails(t *testing.T) {
	t.Run("nothing can be written", func(t *testing.T) {
		i := testInstaller(t)
		blocked(t, i.temp)
		release := offer(t, nil, func(http.ResponseWriter, *http.Request) { t.Error("downloaded it") })
		if err := i.Download(t.Context(), release, func(int) {}); !errors.Is(err, errFolder) {
			t.Errorf("got %v", err)
		}
		contains(t, i.exe, []byte(old))
	})
	t.Run("the old one cannot be renamed", func(t *testing.T) {
		i := testInstaller(t)
		write(t, i.temp, "new")
		blocked(t, i.backup)
		if err := i.Replace(); !errors.Is(err, errFolder) {
			t.Errorf("got %v", err)
		}
		contains(t, i.exe, []byte(old))
		has(t, i, i.exe, i.backup)
	})
	t.Run("the new one cannot be renamed", func(t *testing.T) {
		i := testInstaller(t) // the download is gone, as when an antivirus takes it
		if err := i.Replace(); !errors.Is(err, errFolder) {
			t.Errorf("got %v", err)
		}
		contains(t, i.exe, []byte(old))
		has(t, i, i.exe)
	})
}

func TestUpdateFromTempFolder(t *testing.T) {
	i := testInstaller(t)
	i.tempDir = filepath.Dir(filepath.Dir(i.exe))
	release := offer(t, nil, func(http.ResponseWriter, *http.Request) { t.Error("downloaded it") })
	if err := i.Download(t.Context(), release, func(int) {}); !errors.Is(err, errUnzip) {
		t.Errorf("got %v", err)
	}
	has(t, i, i.exe)
}

func TestCleanUp(t *testing.T) {
	i := testInstaller(t)
	other := filepath.Join(filepath.Dir(i.exe), "My Caddie.old.exe")
	for _, path := range []string{i.temp, i.backup, other} {
		write(t, path, "x")
	}
	i.DeleteTemp()
	has(t, i, i.exe, i.backup, other)
	i.DeleteBackup()
	has(t, i, i.exe, other)
	i.DeleteTemp() // when there is nothing to delete
	i.DeleteBackup()
	has(t, i, i.exe, other)
}

func TestRedirects(t *testing.T) {
	program := []byte("x")
	storage := httptest.NewServer(serve(program))
	defer storage.Close()
	github := httptest.NewTLSServer(http.RedirectHandler(storage.URL, http.StatusFound))
	defer github.Close()
	client := github.Client()
	client.CheckRedirect = stayEncrypted
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, github.URL, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := client.Do(req); err == nil {
		_ = resp.Body.Close()
		t.Error("went from HTTPS to HTTP")
	}

	hop := httptest.NewServer(http.RedirectHandler(storage.URL, http.StatusFound))
	defer hop.Close()
	i := testInstaller(t)
	if req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, hop.URL, http.NoBody); err != nil {
		t.Fatal(err)
	}
	resp, err := i.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if got, err := io.ReadAll(resp.Body); err != nil || !bytes.Equal(got, program) {
		t.Errorf("got %q, %v", got, err)
	}
}

// TestFileInUse has a file in the way that goes away after a moment.
func TestFileInUse(t *testing.T) {
	i := testInstaller(t)
	write(t, i.temp, "new")
	blocked(t, i.backup)
	time.AfterFunc(200*time.Millisecond, func() { _ = os.RemoveAll(i.backup) })
	if err := i.Replace(); err != nil {
		t.Fatal(err)
	}
	contains(t, i.exe, []byte("new"))
	contains(t, i.backup, []byte(old))
}
