// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Command simcaddie runs Pureplay by voice: clubs, aim, mulligans and views.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/dkoshkin/simcaddie/internal/app"
	"github.com/dkoshkin/simcaddie/internal/audio"
	"github.com/dkoshkin/simcaddie/internal/config"
	"github.com/dkoshkin/simcaddie/internal/desktop"
	"github.com/dkoshkin/simcaddie/internal/keys"
	"github.com/dkoshkin/simcaddie/internal/update"
)

var (
	// version is set at build time by GoReleaser. The linker can only set it when it has no code here.
	version string
	// appVersion is what the app calls itself. Builds without a version are named after their commit.
	appVersion = cmp.Or(version, devVersion(debug.ReadBuildInfo()))
)

// devVersion is such as dev-b140b8b, or only dev when the commit is not known.
func devVersion(info *debug.BuildInfo, ok bool) string {
	const dev, short = "dev", 7
	if !ok {
		return dev
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && len(s.Value) >= short {
			return dev + "-" + s.Value[:short]
		}
	}
	return dev
}

func main() {
	ctx, quit := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:], os.Stdout)
	quit()
	if err != nil {
		log.Print(err)
		os.Exit(2)
	}
}

type settings struct {
	addr        string
	game        string
	dir         string
	background  bool
	showVersion bool

	exe       string // this program, or "" when that is not known
	updates   app.Updates
	installer installer // nil when the player has to install updates
}

func run(ctx context.Context, args []string, out io.Writer) error {
	home, err := os.UserConfigDir()
	if err != nil {
		home = "."
	}
	s, err := parseFlags(args, filepath.Join(home, config.Name))
	if err != nil {
		return err
	}
	if s.showVersion {
		_, err := fmt.Fprintln(out, appVersion)
		return err
	}
	if s.dir == filepath.Join(home, config.Name) {
		config.KeepOldFolder(home)
	}
	if abs, err := filepath.Abs(s.dir); err == nil {
		s.dir = abs // starting the speech engine changes the current folder
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	s.updates = update.New(appVersion)
	if s.exe, err = os.Executable(); err != nil {
		log.Printf("cannot install updates or start with the PC: %v", err)
	}
	if s.exe != "" && runtime.GOOS == "windows" { // a Mac would need the whole .app replaced
		s.installer = update.NewInstaller(s.exe)
	}
	return runAgain(ctx, s, args)
}

func parseFlags(args []string, defaultDir string) (*settings, error) {
	s := &settings{}
	flags := flag.NewFlagSet("simcaddie", flag.ContinueOnError)
	flags.StringVar(&s.addr, "addr", "127.0.0.1:8772", "address of the web page")
	flags.StringVar(&s.game, "pureplay", "", "address of Pureplay's Accessory API, instead of the one in Settings")
	flags.StringVar(&s.dir, "data", defaultDir, "folder for settings and the log")
	flags.BoolVar(&s.background, "background", false, "do not open the web page")
	flags.BoolVar(&s.showVersion, "version", false, "print the version and exit")
	return s, flags.Parse(args)
}

// runAgain runs the app, and starts the program again when it installed an update.
func runAgain(ctx context.Context, s *settings, args []string) error {
	dir, err := os.Getwd() // starting the speech engine changes it, and the options can be relative to it
	if err != nil {
		log.Printf("current folder: %v", err)
	}
	updated, err := serve(ctx, s)
	if !updated {
		return err
	}
	return errors.Join(err, startAgain(s, dir, args))
}

// serve runs the app until ctx is done, or until it has installed an update.
func serve(ctx context.Context, s *settings) (updated bool, err error) {
	url := "http://" + s.addr + "/"
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", s.addr)
	if err != nil {
		log.Printf("%v; it is probably already running, so opening its page", err)
		return false, desktop.OpenBrowser(url)
	}
	defer logToFile(s.dir)()
	if s.installer != nil {
		s.installer.DeleteTemp() // from a download that was cut off
	}

	ctx, quit := context.WithCancel(ctx)
	defer quit()
	var restarting atomic.Bool
	opts := s.appOptions()
	opts.Restart = func() {
		restarting.Store(ctx.Err() == nil) // not when the player has just quit
		quit()
	}
	a, err := app.New(opts)
	if err != nil {
		return false, errors.Join(err, listener.Close())
	}

	server := serveWeb(listener, a.Handler())
	log.Printf("open %s", url) //nolint:gosec // Whoever starts the app chooses it.
	if !s.background {
		if err := desktop.OpenBrowser(url); err != nil {
			log.Printf("open page: %v", err)
		}
	}
	go a.Run(ctx)
	desktop.RunTray(ctx, desktop.Tray{App: a, URL: url, Quit: quit})
	quit()
	a.FinishInstall()
	return restarting.Load(), server.Close()
}

// serveWeb serves the web page until the server is closed.
func serveWeb(listener net.Listener, handler http.Handler) *http.Server {
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			log.Printf("web page: %v", err)
		}
	}()
	return server
}

// logToFile also sends the log to a file, new each run, because the Windows build has no console. It
// goes on without one when that fails. Call stop at the end.
func logToFile(dir string) (stop func()) {
	f, err := os.Create(filepath.Join(dir, "log.txt")) //nolint:gosec // The folder for settings.
	if err != nil {
		return func() {}
	}
	log.SetOutput(io.MultiWriter(f, os.Stderr))
	return func() {
		log.SetOutput(os.Stderr)
		_ = f.Close()
	}
}

// appOptions has everything but Restart, which depends on how the app is run.
func (s *settings) appOptions() *app.Options {
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = s.dir
	}
	return &app.Options{
		SettingsPath: filepath.Join(s.dir, "config.json"),
		CacheDir:     filepath.Join(cache, config.Name),
		Version:      appVersion,
		PureplayAddr: s.game,
		Press:        keys.Press,
		Tone:         audio.PlayTone,
		Speakers:     speakers(),
		Mic:          microphone(),
		Startup:      startup(s.exe),
		Updates:      s.updates,
		Installer:    s.installer,
	}
}
