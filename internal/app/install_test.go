// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dkoshkin/simcaddie/internal/pureplay"
	"github.com/dkoshkin/simcaddie/internal/update"
)

const doInstall, deleteBackup = "install", "delete backup"

type fakeInstaller struct {
	mu          sync.Mutex
	did         []string
	slow        time.Duration // the download takes
	err         error         // of the download
	slowReplace time.Duration
	stuck       error // of the replacing
}

func (i *fakeInstaller) note(what string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.did = append(i.did, what)
}

func (i *fakeInstaller) Download(_ context.Context, r *update.Release, progress func(int)) error {
	i.note("download " + r.Version)
	progress(40)
	time.Sleep(i.slow)
	return i.err
}

func (i *fakeInstaller) Replace() error {
	i.note("replace")
	time.Sleep(i.slowReplace)
	return i.stuck
}

func (i *fakeInstaller) DeleteBackup() { i.note(deleteBackup) }

func (i *fakeInstaller) has(t *testing.T, want ...string) {
	t.Helper()
	synctest.Wait()
	i.mu.Lock()
	defer i.mu.Unlock()
	if !slices.Equal(i.did, want) {
		t.Fatalf("did %q, want %q", i.did, want)
	}
}

// testInstall runs an app that was offered version 0.2.0, on a fake clock.
func testInstall(t *testing.T, i *fakeInstaller, test func(t *testing.T, a *App)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		a, _ := newTestApp(t)
		a.opts.Installer = i
		a.opts.Restart = func() { i.note("restart") }
		a.newer = newRelease()
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { a.runInstall(ctx); close(done) }()
		defer func() { stop(); <-done }()
		test(t, a)
	})
}

func (a *App) round(playing bool) {
	a.update(func() { a.onEvent(&pureplay.Snapshot{Playing: playing}) })
}

func clickInstall(t *testing.T, a *App) {
	t.Helper()
	if err := a.act(&action{Do: doInstall}); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateAction(t *testing.T) {
	i := &fakeInstaller{slow: time.Minute}
	testInstall(t, i, func(t *testing.T, a *App) {
		t.Helper()
		if s := a.view().Install; s != (installView{Supported: true}) {
			t.Errorf("before: %+v", s)
		}
		clickInstall(t, a)
		clickInstall(t, a)
		i.has(t, "download 0.2.0")
		if s := a.view().Install; s != (installView{Supported: true, Running: true, Percent: 40}) {
			t.Errorf("during: %+v", s)
		}
		a.say("jupiter go to sleep")
		if !a.view().Paused {
			t.Error("the download holds up commands")
		}
		clickInstall(t, a)
		time.Sleep(time.Minute)
		i.has(t, "download 0.2.0", "replace", "restart")
		clickInstall(t, a) // while it closes
		time.Sleep(time.Hour)
		i.has(t, "download 0.2.0", "replace", "restart")
	})
}

func TestNoUpdateDuringRound(t *testing.T) {
	i := &fakeInstaller{}
	testInstall(t, i, func(t *testing.T, a *App) {
		t.Helper()
		refused := func() {
			t.Helper()
			if err := a.act(&action{Do: doInstall}); err == nil || !a.view().Install.Round {
				t.Errorf("got %v, %+v", err, a.view().Install)
			}
			i.has(t)
		}
		a.round(true)
		refused()
		a.round(false)
		if a.view().Install.Round {
			t.Error("still in a round after it ended")
		}
		a.round(true)
		refused()
		a.handler.Disconnected(pureplay.Disconnect{})
		clickInstall(t, a)
		i.has(t, "download 0.2.0", "replace", "restart")
	})
}

func TestRoundStartsDuringDownload(t *testing.T) {
	i := &fakeInstaller{slow: time.Minute}
	testInstall(t, i, func(t *testing.T, a *App) {
		t.Helper()
		clickInstall(t, a)
		i.has(t, "download 0.2.0")
		a.round(true)
		time.Sleep(time.Minute)
		i.has(t, "download 0.2.0")
		if s := a.view().Install; !s.Ready || !s.Round || s.Running {
			t.Errorf("waiting: %+v", s)
		}
		if err := a.act(&action{Do: doInstall}); err == nil {
			t.Error("accepted a click during the round")
		}
		a.round(false)
		time.Sleep(time.Hour)
		i.has(t, "download 0.2.0") // not by itself
		clickInstall(t, a)
		i.has(t, "download 0.2.0", "replace", "restart")
	})
}

func TestInstallProblems(t *testing.T) {
	i := &fakeInstaller{err: errors.New("the download was damaged")}
	testInstall(t, i, func(t *testing.T, a *App) {
		t.Helper()
		shows := func(want string) {
			t.Helper()
			synctest.Wait()
			if s := a.view(); s.Install.Problem != want || s.Install.Running || s.Install.Ready || s.Newer == nil {
				t.Errorf("shows %+v", s.Install)
			}
		}
		clickInstall(t, a)
		shows("The download was damaged.")
		i.err, i.stuck = nil, errors.New("cannot write to the simcaddie folder")
		clickInstall(t, a) // downloads again
		shows("Cannot write to the simcaddie folder.")
		i.stuck = nil
		clickInstall(t, a)
		const get, put = "download 0.2.0", "replace"
		i.has(t, get, get, put, get, put, "restart")
	})
}

// TestUpdateChanges has the offer change while it is downloaded.
func TestUpdateChanges(t *testing.T) {
	i := &fakeInstaller{slow: time.Minute}
	testInstall(t, i, func(t *testing.T, a *App) {
		t.Helper()
		clickInstall(t, a)
		i.has(t, "download 0.2.0")
		setCheck(t, a, false)
		time.Sleep(time.Minute)
		i.has(t, "download 0.2.0")
		if err := a.act(&action{Do: doInstall}); err == nil {
			t.Error("installs what is not offered")
		}
		a.update(func() { a.newer = &update.Release{Version: "0.3.0"} })
		if a.view().Install.Ready {
			t.Error("says that another version is ready")
		}
		clickInstall(t, a)
		time.Sleep(time.Minute)
		i.has(t, "download 0.2.0", "download 0.3.0", "replace", "restart")
	})
}

// TestBackupIsKept has speech recognition that cannot start, so the player may want the old version.
func TestBackupIsKept(t *testing.T) {
	a, _ := newTestApp(t)
	a.known = nil
	i := &fakeInstaller{}
	a.opts.Installer = i
	a.opts.CacheDir = filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(a.opts.CacheDir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	a.runSpeech(t.Context())
	if a.view().Speech.Text == "" || len(i.did) != 0 {
		t.Errorf("speech is %+v, did %q", a.view().Speech, i.did)
	}
}

// TestRoundFromPureplay follows a round of the fake game.
func TestRoundFromPureplay(t *testing.T) {
	a, g := play(t)
	inRound := func() bool { return a.view().Install.Round }
	if inRound() {
		t.Error("in a round before it started")
	}
	g.NewShot(1, "d")
	until(t, "in a round", inRound)
	g.End()
	until(t, "the round ended", func() bool { return !inRound() })
	g.NewShot(1, "d")
	until(t, "in the next round", inRound)
	g.Disconnect()
	until(t, "disconnected", func() bool { return !inRound() })
}

// TestQuitDuringInstall must not end while the program is halfway replaced, or start replacing it.
func TestQuitDuringInstall(t *testing.T) {
	for name, x := range map[string]struct {
		quitAfter, took time.Duration
		did             []string
	}{
		"downloading": {30 * time.Second, 0, []string{"download 0.2.0"}},
		"replacing":   {61 * time.Second, 4 * time.Second, []string{"download 0.2.0", "replace", "restart"}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a, _ := newTestApp(t)
				i := &fakeInstaller{slow: time.Minute, slowReplace: 5 * time.Second}
				a.opts.Installer, a.opts.Restart, a.newer = i, func() { i.note("restart") }, newRelease()
				ctx, quit := context.WithCancel(t.Context())
				go a.runInstall(ctx)
				clickInstall(t, a)
				time.Sleep(x.quitAfter)
				quit()
				start := time.Now()
				a.FinishInstall()
				if took := time.Since(start); took != x.took {
					t.Errorf("waited %v, want %v", took, x.took)
				}
				time.Sleep(time.Hour)
				i.has(t, x.did...)
			})
		})
	}
}
