// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dkoshkin/simcaddie/internal/config"
	"github.com/dkoshkin/simcaddie/internal/pureplay"
	"github.com/dkoshkin/simcaddie/internal/update"
	"github.com/dkoshkin/simcaddie/test/fakes"
	"github.com/dkoshkin/simcaddie/test/helpers"
)

const (
	oldVersion, newVersion, newerVersion = "0.1.0", "0.2.0", "0.3.0"

	doPause, doAutoUpdate = "pause", "autoUpdate"

	get, put  = "download 0.2.0", "replace"
	restarted = "restart"
)

const (
	threeDays = 72 * time.Hour                     // what the README promises
	moment    = time.Second                        // enough for everything that does not have to wait
	longTime  = autoAfter + autoRetry + checkEvery // enough for everything that does
)

// autoTest is an app that looks for updates and installs them, on a fake clock.
type autoTest struct {
	*App
	github    *fakes.Updates
	installer *fakes.Installer
}

// testAuto offers a release. Pureplay has not been looked for yet.
func testAuto(t *testing.T, r *update.Release, i *fakes.Installer, test func(t *testing.T, a *autoTest)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		a := &autoTest{github: fakes.NewUpdates(r, nil), installer: i}
		a.App, _ = newTestApp(t)
		a.opts.Version, a.opts.Updates, a.opts.Installer = oldVersion, a.github, i
		a.opts.Restart = func() { i.Note(restarted) }
		helpers.Background(t, a.runUpdates)
		helpers.Background(t, a.runInstall)
		time.Sleep(moment)
		test(t, a)
	})
}

// published is version 0.2.0, which came out this long ago on the fake clock.
func published(ago time.Duration) *update.Release {
	r := fakes.NewRelease()
	r.Published = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).Add(-ago)
	return r
}

func old() *update.Release { return published(threeDays) }

func patch() *update.Release {
	r := fakes.NewRelease()
	r.IsPatch = true
	return r
}

// pass lets time go by. The app looks what to do each minute instead of each tickEvery, or days would take
// long to test.
func (a *autoTest) pass(wait time.Duration) {
	for end := time.Now().Add(wait); ; {
		a.tick(time.Now())
		synctest.Wait()
		left := time.Until(end)
		if left <= 0 {
			return
		}
		time.Sleep(min(left, time.Minute))
	}
}

// noPureplay is an attempt to connect that nothing answers.
func (a *autoTest) noPureplay() {
	a.handler.Disconnected(pureplay.Disconnect{NoAnswer: true})
	a.pass(moment)
}

// disconnect is a connection that ends, or an attempt that Pureplay turns away.
func (a *autoTest) disconnect() {
	a.handler.Disconnected(pureplay.Disconnect{})
	a.pass(moment)
}

func (a *autoTest) connect() {
	a.handler.Connected("token", true)
	a.pass(moment)
}

func (a *autoTest) closePureplay() {
	a.disconnect()
	a.noPureplay()
}

// isAfter waits, and then checks everything that was done so far.
func (a *autoTest) isAfter(t *testing.T, wait time.Duration, want ...string) {
	t.Helper()
	a.pass(wait)
	did(t, a.installer, want...)
}

func TestAutoUpdate(t *testing.T) {
	testAuto(t, old(), &fakes.Installer{SlowDownload: time.Minute}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.noPureplay()
		if s := a.view().Install; s != (installView{Supported: true, Running: true, Auto: true, Percent: 40}) {
			t.Errorf("during: %+v", s)
		}
		a.isAfter(t, time.Minute, get, put, restarted)
		a.isAfter(t, longTime, get, put, restarted)
	})
}

func TestAutoUpdateAtStart(t *testing.T) {
	testAuto(t, old(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.isAfter(t, time.Hour) // still trying to connect for the first time
		a.connect()
		a.isAfter(t, time.Hour)
	})
	testAuto(t, old(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.noPureplay()
		a.isAfter(t, 0, get, put, restarted)
	})
}

func TestAutoUpdateWaitsForRelease(t *testing.T) {
	testAuto(t, published(threeDays-checkEvery/2), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.noPureplay()
		if a.view().Newer == nil {
			t.Error("not offered")
		}
		a.isAfter(t, checkEvery/2-time.Minute)
		a.isAfter(t, time.Minute, get, put, restarted) // before the next check
	})
	testAuto(t, fakes.NewRelease(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.noPureplay()
		a.isAfter(t, longTime)
		if a.view().Newer == nil {
			t.Error("does not offer a release without a time")
		}
	})
}

func TestAutoUpdateWaitsForQuiet(t *testing.T) {
	do := func(a *autoTest, x action) {
		if err := a.act(&x); err != nil {
			panic(err)
		}
	}
	for name, x := range map[string]struct{ start, stop func(a *autoTest) }{
		"connected": {(*autoTest).connect, (*autoTest).closePureplay},
		"approving": {func(a *autoTest) { a.handler.Approving() }, (*autoTest).closePureplay},
		"turned down": {
			func(a *autoTest) { a.handler.Disconnected(pureplay.Disconnect{Refused: true}) },
			(*autoTest).closePureplay,
		},
		"paused": {
			func(a *autoTest) { do(a, action{Do: doPause, On: true}) },
			func(a *autoTest) { do(a, action{Do: doPause}) },
		},
		"microphone test": {
			func(a *autoTest) { a.update(func() { a.mic.testUntil = time.Now().Add(100 * time.Hour) }) },
			func(a *autoTest) { do(a, action{Do: "mic.test"}) },
		},
		"microphone of the page": {
			func(a *autoTest) {
				a.update(func() { a.mic.source, a.mic.heardAt = "page", time.Now().Add(100*time.Hour) })
			},
			func(a *autoTest) { a.update(func() { a.mic.stop("") }) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			testAuto(t, old(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
				t.Helper()
				x.start(a)
				if name != "connected" && name != "approving" && name != "turned down" {
					a.noPureplay()
				}
				a.isAfter(t, 10*time.Hour)
				x.stop(a)
				a.isAfter(t, moment, get, put, restarted)
			})
		})
	}
}

func TestAutoUpdateAfterDisconnect(t *testing.T) {
	testAuto(t, old(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.connect()
		a.disconnect() // lost for a moment
		a.connect()
		a.isAfter(t, time.Hour)
		a.disconnect()
		a.disconnect() // it answered, and turned simcaddie away
		a.isAfter(t, time.Hour)
		a.noPureplay()
		a.isAfter(t, 0, get, put, restarted)
	})
}

// TestAutoUpdateFromAnotherComputer has a network that goes down, which looks the same as closing Pureplay.
func TestAutoUpdateFromAnotherComputer(t *testing.T) {
	testAuto(t, old(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
		t.Helper()
		if err := a.act(&action{Do: doPureplay, Name: "192.168.1.20"}); err != nil {
			t.Fatal(err)
		}
		a.connect()
		a.round(true)
		a.disconnect()
		a.noPureplay()
		a.noPureplay()
		a.isAfter(t, time.Hour)
		a.connect() // and the round is over
		a.closePureplay()
		a.isAfter(t, 0, get, put, restarted)
	})
}

func TestConnectDuringAutoUpdate(t *testing.T) {
	testAuto(t, old(), &fakes.Installer{SlowDownload: time.Minute}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.noPureplay()
		a.connect()
		a.isAfter(t, time.Hour, get)
		if s := a.view().Install; !s.Ready || s.Running {
			t.Errorf("waiting: %+v", s)
		}
		a.closePureplay()
		a.isAfter(t, 0, get, put, restarted)
	})
}

func TestAutoUpdateAsksAgain(t *testing.T) {
	another := published(0)
	another.Version = newerVersion
	for name, found := range map[string]*update.Release{"taken back": nil, "replaced": another} {
		t.Run(name, func(t *testing.T) {
			testAuto(t, old(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
				t.Helper()
				a.github.Set(found, nil)
				a.noPureplay()
				a.isAfter(t, time.Hour)
				if got := a.view().Newer; got != found {
					t.Errorf("offers %+v, want %+v", got, found)
				}
			})
		})
	}
}

func TestAutoUpdateOnce(t *testing.T) {
	testAuto(t, old(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.noPureplay()
		a.isAfter(t, 0, get, put, restarted)
		cfg, err := config.Load(a.opts.SettingsPath)
		if err != nil || cfg.TriedUpdate != newVersion {
			t.Fatalf("saved %q, %v", cfg.TriedUpdate, err)
		}
	})
	// The player put the old version back.
	testAuto(t, old(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.update(func() { a.cfg.TriedUpdate = newVersion })
		a.noPureplay()
		a.isAfter(t, longTime)
		another := old()
		another.Version = newerVersion
		a.github.Set(another, nil)
		a.isAfter(t, checkEvery+moment, "download 0.3.0", put, restarted)
	})
	testAuto(t, old(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.update(func() { a.cfg.TriedUpdate = newVersion })
		clickInstall(t, a.App)
		a.isAfter(t, moment, get, put, restarted)
	})
}

// TestClickedUpdateOnce has a version that was installed with a click, and did not work.
func TestClickedUpdateOnce(t *testing.T) {
	testAuto(t, old(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
		t.Helper()
		clickInstall(t, a.App)
		a.isAfter(t, moment, get, put, restarted)
		if cfg, err := config.Load(a.opts.SettingsPath); err != nil || cfg.TriedUpdate != newVersion {
			t.Errorf("saved %q, %v", cfg.TriedUpdate, err)
		}
	})
}

// TestAutoUpdateNotBack has a bad version that was taken back, after an older one was bad too.
func TestAutoUpdateNotBack(t *testing.T) {
	testAuto(t, old(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.update(func() { a.cfg.TriedUpdate = newerVersion })
		a.noPureplay()
		a.isAfter(t, longTime)
	})
}

// TestAnotherVersionAfterFailure does not wait as long as the version that failed.
func TestAnotherVersionAfterFailure(t *testing.T) {
	i := &fakes.Installer{ReplaceError: errors.New("cannot write to the simcaddie folder")}
	testAuto(t, old(), i, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.noPureplay()
		a.isAfter(t, 0, get, put)
		i.ReplaceError = nil
		another := old()
		another.Version = newerVersion
		a.github.Set(another, nil)
		a.isAfter(t, checkEvery+moment, get, put, "download 0.3.0", put, restarted)
	})
}

// TestQuitDuringFailedInstall must not count a version as tried that never ran.
func TestQuitDuringFailedInstall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _ := newTestApp(t)
		a.opts.Installer = &fakes.Installer{SlowReplace: moment, ReplaceError: errors.New("access is denied")}
		a.newer = patch()
		ctx, quit := context.WithCancel(t.Context())
		go a.runInstall(ctx)
		clickInstall(t, a)
		synctest.Wait()
		quit()
		a.FinishInstall()
		if cfg, err := config.Load(a.opts.SettingsPath); err != nil || cfg.TriedUpdate != "" {
			t.Errorf("saved %q, %v", cfg.TriedUpdate, err)
		}
	})
}

func TestAutoUpdateCannotSave(t *testing.T) {
	testAuto(t, old(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.update(func() { a.opts.SettingsPath = filepath.Join(t.TempDir(), "missing", "config.json") })
		a.noPureplay()
		a.isAfter(t, time.Hour, get)
		if s := a.view(); s.Problem == "" || s.Install.Running || s.Install.Problem == "" {
			t.Errorf("shows %q, %+v", s.Problem, s.Install)
		}
		clickInstall(t, a.App) // the player decides
		a.isAfter(t, moment, get, get, put, restarted)
	})
}

func TestAutoUpdateFails(t *testing.T) {
	broken := errors.New("the download was damaged")
	for name, x := range map[string]struct {
		release *update.Release
		wait    time.Duration
	}{
		"regular": {old(), 24 * time.Hour}, "patch": {patch(), time.Hour},
	} {
		t.Run("download of a "+name, func(t *testing.T) {
			testAuto(t, x.release, &fakes.Installer{DownloadError: broken}, func(t *testing.T, a *autoTest) {
				t.Helper()
				a.noPureplay()
				if s := a.view().Install; s.Problem != "The download was damaged." || s.Running {
					t.Errorf("shows %+v", s)
				}
				a.isAfter(t, x.wait-time.Minute, get)
				a.isAfter(t, 2*time.Minute, get, get)
			})
		})
	}
	t.Run("replacing", func(t *testing.T) {
		i := &fakes.Installer{ReplaceError: errors.New("cannot write to the simcaddie folder")}
		testAuto(t, old(), i, func(t *testing.T, a *autoTest) {
			t.Helper()
			a.update(func() { a.cfg.TriedUpdate = oldVersion })
			a.noPureplay()
			a.isAfter(t, 23*time.Hour, get, put)
			if a.cfg.TriedUpdate != oldVersion {
				t.Error("counts as tried, but it never ran")
			}
			a.isAfter(t, 2*time.Hour, get, put, get, put)
		})
	})
	t.Run("asking", func(t *testing.T) {
		testAuto(t, old(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
			t.Helper()
			a.github.Set(nil, errors.New("no such host"))
			a.noPureplay()
			a.isAfter(t, 0)
			a.github.Set(old(), nil)
			a.isAfter(t, time.Hour-time.Minute)
			a.isAfter(t, 2*time.Minute, get, put, restarted)
		})
	})
}

func TestClickDuringAutoUpdate(t *testing.T) {
	testAuto(t, old(), &fakes.Installer{SlowDownload: time.Minute}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.noPureplay()
		a.connect()
		a.round(true)
		if err := a.act(&action{Do: doInstall}); err == nil {
			t.Error("accepted a click during a round")
		}
		a.round(false)
		clickInstall(t, a.App)
		if a.view().Install.Auto {
			t.Error("still automatic after a click")
		}
		a.isAfter(t, time.Minute, get, put, restarted) // while connected
	})
}

func TestAutoUpdateSetting(t *testing.T) {
	set := func(t *testing.T, a *autoTest, do string, on bool) {
		t.Helper()
		if err := a.act(&action{Do: do, On: on}); err != nil {
			t.Fatal(err)
		}
	}
	for _, do := range []string{doAutoUpdate, doUpdates} {
		testAuto(t, old(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
			t.Helper()
			if !a.view().AutoUpdate {
				t.Error("off by default")
			}
			set(t, a, do, false)
			a.noPureplay()
			a.isAfter(t, longTime)
			set(t, a, do, true)
			a.isAfter(t, moment, get, put, restarted)
		})
		testAuto(t, old(), &fakes.Installer{SlowDownload: time.Minute}, func(t *testing.T, a *autoTest) {
			t.Helper()
			a.noPureplay()
			set(t, a, do, false)
			a.isAfter(t, longTime, get)
		})
	}
	testAuto(t, old(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.update(func() { a.opts.Installer = nil })
		a.noPureplay()
		a.isAfter(t, longTime)
		if s := a.view(); s.Install.Supported || s.Newer == nil {
			t.Errorf("shows %+v, %+v", s.Install, s.Newer)
		}
	})
}

func TestPatchUpdate(t *testing.T) {
	testAuto(t, nil, &fakes.Installer{}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.connect()
		a.github.Set(patch(), nil)
		a.isAfter(t, checkEvery/2)
		if a.view().Newer != nil {
			t.Fatal("found it before the next check")
		}
		a.closePureplay() // looks right away
		a.isAfter(t, 0, get, put, restarted)
	})
	testAuto(t, nil, &fakes.Installer{}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.noPureplay()
		a.github.Set(patch(), nil)
		a.isAfter(t, checkEvery, get, put, restarted)
	})
	testAuto(t, patch(), &fakes.Installer{}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.connect()
		a.isAfter(t, longTime)
	})
}

func TestUpdateFromMenu(t *testing.T) {
	testAuto(t, published(0), &fakes.Installer{SlowDownload: time.Minute}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.connect()
		a.round(true)
		if u := a.Update(); u.Version != newVersion || !u.CanInstall || !u.InRound || u.IsRunning {
			t.Errorf("in a round: %+v", u)
		}
		a.InstallUpdate()
		a.isAfter(t, time.Hour)
		a.round(false)
		a.InstallUpdate()
		a.isAfter(t, moment, get)
		if u := a.Update(); u.InRound || !u.IsRunning {
			t.Errorf("while it runs: %+v", u)
		}
		a.isAfter(t, time.Minute, get, put, restarted)
	})
	testAuto(t, old(), &fakes.Installer{SlowDownload: time.Minute}, func(t *testing.T, a *autoTest) {
		t.Helper()
		a.noPureplay()
		if a.Update().IsRunning {
			t.Error("cannot be chosen during an automatic download")
		}
	})
}
