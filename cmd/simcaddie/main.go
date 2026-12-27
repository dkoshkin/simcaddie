// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Command simcaddie runs Pureplay by voice: clubs, aim, mulligans and views.
package main

import (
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
	"time"

	"github.com/dkoshkin/simcaddie/internal/app"
	"github.com/dkoshkin/simcaddie/internal/audio"
	"github.com/dkoshkin/simcaddie/internal/config"
	"github.com/dkoshkin/simcaddie/internal/desktop"
	"github.com/dkoshkin/simcaddie/internal/keys"
	"github.com/dkoshkin/simcaddie/internal/update"
)

// version is set at build time by GoReleaser.
var version = "dev"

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
	addr       string
	game       string
	dir        string
	background bool
}

func run(ctx context.Context, args []string, out io.Writer) error {
	home, err := os.UserConfigDir()
	if err != nil {
		home = "."
	}
	defaultDir := filepath.Join(home, config.Name)

	var s settings
	flags := flag.NewFlagSet("simcaddie", flag.ContinueOnError)
	flags.StringVar(&s.addr, "addr", "127.0.0.1:8772", "address of the web page")
	flags.StringVar(&s.game, "pureplay", "", "address of Pureplay's Accessory API, instead of the one in Settings")
	flags.StringVar(&s.dir, "data", defaultDir, "folder for settings and the log")
	flags.BoolVar(&s.background, "background", false, "do not open the web page")
	showVersion := flags.Bool("version", false, "print the version and exit")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *showVersion {
		_, err := fmt.Fprintln(out, version)
		return err
	}

	if s.dir == defaultDir {
		config.KeepOldFolder(home)
	}
	if abs, err := filepath.Abs(s.dir); err == nil {
		s.dir = abs // starting the speech engine changes the current folder
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	return serve(ctx, &s)
}

// serve runs the app until ctx is done.
func serve(ctx context.Context, s *settings) error {
	url := "http://" + s.addr + "/"
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", s.addr)
	if err != nil {
		log.Printf("%v; it is probably already running, so opening its page", err)
		return desktop.OpenBrowser(url)
	}
	// The Windows build has no console, so the log also goes to a file, new each run.
	if f, err := os.Create(filepath.Join(s.dir, "log.txt")); err == nil {
		defer func() {
			log.SetOutput(os.Stderr)
			_ = f.Close()
		}()
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = s.dir
	}
	a, err := app.New(&app.Options{
		SettingsPath: filepath.Join(s.dir, "config.json"),
		CacheDir:     filepath.Join(cache, config.Name),
		Version:      version,
		PureplayAddr: s.game,
		Press:        keys.Press,
		Tone:         audio.PlayTone,
		Speakers:     speakers(),
		Mic:          microphone(),
		Startup:      startup(),
		Updates:      update.New(version),
	})
	if err != nil {
		return errors.Join(err, listener.Close())
	}

	server := &http.Server{Handler: a.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			log.Printf("web page: %v", err)
		}
	}()
	log.Printf("open %s", url)
	if !s.background {
		if err := desktop.OpenBrowser(url); err != nil {
			log.Printf("open page: %v", err)
		}
	}
	ctx, quit := context.WithCancel(ctx)
	defer quit()
	go a.Run(ctx)
	desktop.RunTray(ctx, desktop.Tray{App: a, URL: url, Quit: quit})
	return server.Close()
}
