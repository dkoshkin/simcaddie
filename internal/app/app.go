// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package app is SimCaddie itself: what was heard, what to do about it, and what to show.
package app

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/dkoshkin/simcaddie/internal/config"
	"github.com/dkoshkin/simcaddie/internal/phrases"
	"github.com/dkoshkin/simcaddie/internal/pureplay"
	"github.com/dkoshkin/simcaddie/internal/update"
)

const (
	tickEvery  = 250 * time.Millisecond
	micTimeout = 3 * time.Second // without audio, before the microphone counts as off
)

// Options are the parts that depend on the PC.
type Options struct {
	SettingsPath string
	Version      string     // of this app
	PureplayAddr string     // instead of the one in the settings, or ""
	CacheDir     string     // where the speech engine is unpacked
	Mic          Microphone // nil when only the web page can read one
	Press        func(key string) error
	Tone         func(speaker string, good bool) // an empty name is the default output device
	Speakers     func() []string                 // the output devices; nil when they cannot be chosen
	Startup      Startup                         // nil when the app cannot start with the PC
	Updates      Updates                         // nil when it cannot look for them
	Installer    Installer                       // nil when the player has to install them
	Restart      func()                          // closes the app and starts the installed version
}

// App holds all state behind one lock. The microphone, Pureplay and the web page each
// change it, and everything on screen is worked out from it.
type App struct {
	mu     sync.Mutex
	opts   Options
	cfg    config.Config
	game   game
	client *pureplay.Client
	// handler is what the client reports to. It is replaced along with the client.
	handler *gameHandler
	book    *phrases.Phrasebook
	known   func(string) bool // whether the model has a word; nil until it is loaded
	paused  bool

	want      *want
	pending   map[string]pendingReply // by command id
	commandNo int
	followBy  time.Time
	history   []*Entry // newest first

	speechProblem string
	micOn         bool      // whether the PC's own microphone should be open
	testUntil     time.Time // when the microphone test ends, or zero
	micSource     string    // who is feeding audio: "pc" for its own microphone, a browser session, or ""
	micProblem    string
	micHeardAt    time.Time
	soundAt       time.Time // last time the audio was not pure zeros
	rate          int
	level         int // what the page shows, 0 to 10

	newer        *update.Release // that is available, or nil
	checkChanged chan struct{}   // checking for updates was turned on or off
	install      install
	installNow   chan struct{} // the player asked for it
	replacing    chan struct{} // has something in it while the program is replaced

	speakerProblem string // why the chosen output device cannot be used, or ""

	saveProblem    string
	audioIn        chan audioChunk
	newBook        chan struct{}
	micChanged     chan struct{} // another microphone was chosen, or micOn changed
	speakerChanged chan struct{} // another output device was chosen
	gameChanged    chan struct{} // the client was replaced
	watchers       chan struct{} // closed and replaced on every change
}

// New loads the settings and makes an app that is not listening yet.
func New(opts *Options) (*App, error) {
	cfg, err := config.Load(opts.SettingsPath)
	if err != nil {
		return nil, err
	}
	addr, err := pureplay.Address(cfg.Pureplay)
	if err != nil {
		log.Printf("settings: %v", err)
		addr = cfg.Pureplay // it cannot connect, and the page shows why
	}
	if opts.PureplayAddr != "" {
		if addr, err = pureplay.Address(opts.PureplayAddr); err != nil {
			return nil, fmt.Errorf("-pureplay: %w", err)
		}
	}
	a := &App{
		opts:           *opts,
		cfg:            cfg,
		game:           game{link: linkSearching},
		pending:        map[string]pendingReply{},
		audioIn:        make(chan audioChunk, 100),
		newBook:        make(chan struct{}, 1),
		micChanged:     make(chan struct{}, 1),
		speakerChanged: make(chan struct{}, 1),
		checkChanged:   make(chan struct{}, 1),
		installNow:     make(chan struct{}, 1),
		replacing:      make(chan struct{}, 1),
		gameChanged:    make(chan struct{}, 1),
		watchers:       make(chan struct{}),
	}
	a.useGame(addr)
	a.rebuild()
	return a, nil
}

// Run connects to Pureplay and listens, until ctx is done.
func (a *App) Run(ctx context.Context) {
	go a.runGame(ctx)
	go a.runMic(ctx)
	go a.runSpeech(ctx)
	go a.watchSpeaker(ctx)
	go a.refreshStartup()
	go a.runUpdates(ctx)
	go a.runInstall(ctx)
	ticker := time.NewTicker(tickEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			a.tick(now)
		}
	}
}

// update runs f with the lock held and tells everyone watching.
func (a *App) update(f func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	f()
	a.followPureplay()
	a.changed()
}

func (a *App) changed() {
	close(a.watchers)
	a.watchers = make(chan struct{})
}

func (a *App) save() {
	a.saveProblem = ""
	if err := a.cfg.Save(a.opts.SettingsPath); err != nil {
		log.Printf("save: %v", err)
		a.saveProblem = "Changes could not be saved: " + err.Error()
	}
}

func poke(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// rebuild makes the phrasebook again after the wake word, commands or clubs change.
func (a *App) rebuild() {
	known := a.known
	if known == nil {
		known = func(string) bool { return true }
	}
	a.book = phrases.New(a.cfg.Wake, a.cfg.Keys, a.cfg.Bags, known)
	if a.known != nil && len(a.book.Dropped) > 0 {
		log.Printf("speech: phrases with unknown words: %q", a.book.Dropped)
	}
	poke(a.newBook)
}

// tick moves things that depend on time passing rather than on something happening.
func (a *App) tick(now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.micSource != "" && now.Sub(a.micHeardAt) > micTimeout {
		a.micSource, a.level = "", 0
		a.changed()
	}
	if !a.testUntil.IsZero() && !now.Before(a.testUntil) {
		a.testUntil = time.Time{}
		a.followPureplay()
		a.changed()
	}
	if !a.followBy.IsZero() && now.After(a.followBy) {
		a.followBy = time.Time{}
		a.changed()
	}
	for id, p := range a.pending {
		if now.After(p.until) {
			log.Printf("pureplay: no answer to command %s", id)
			a.reply(id, nil)
			a.changed()
		}
	}
	if w := a.want; w != nil && !w.done && now.After(w.until) {
		a.dropWant("No shot was ready within a minute, so this was dropped.")
		a.changed()
	}
}
