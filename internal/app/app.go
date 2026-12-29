// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Package app is simcaddie itself: what was heard, what to do about it, and what to show.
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

const tickEvery = 250 * time.Millisecond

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
	mu   sync.Mutex
	opts Options
	cfg  config.Config

	// The connection to Pureplay.
	game        game
	addr        string // of Pureplay, as host:port
	client      *pureplay.Client
	handler     *gameHandler            // what the client reports to; replaced along with it
	gameChanged signal                  // the client was replaced
	pending     map[string]pendingReply // by command id
	commandNo   int

	// What was said, and what came of it.
	book     *phrases.Phrasebook
	says     []sayView // what to say for each club, made along with book
	paused   bool
	followBy time.Time
	repeat   repeat
	want     *want
	history  []*Entry // newest first

	// The speech engine.
	known         func(string) bool // whether the model has a word; nil until it is loaded
	speechProblem string
	audioIn       chan audioChunk
	newBook       signal // the recognizer has to start over

	// The microphone and the output device.
	mic            micState
	micChanged     signal // another microphone was chosen, or mic.isOn changed
	speakerProblem string // why the chosen output device cannot be used, or ""
	speakerChanged signal // another output device was chosen

	// Updates of the app.
	newer         *update.Release // that is available, or nil
	checkChanged  signal          // checking for updates was turned on or off
	install       install
	installNow    signal        // the player asked for it
	autoUpdateNow signal        // it can be installed without a click
	hadGame       bool          // connected to Pureplay since the last time it was closed
	replacing     chan struct{} // has something in it while the program is replaced

	saveProblem string
	watchers    chan struct{} // closed and replaced on every change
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
		newBook:        newSignal(),
		micChanged:     newSignal(),
		speakerChanged: newSignal(),
		checkChanged:   newSignal(),
		installNow:     newSignal(),
		autoUpdateNow:  newSignal(),
		replacing:      make(chan struct{}, 1),
		gameChanged:    newSignal(),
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
	a.checkRepeat()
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
	a.says = a.sayViews()
	a.newBook.send()
}

// tick moves things that depend on time passing rather than on something happening.
func (a *App) tick(now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	// Each of these says whether it changed something.
	for _, expire := range []func(now time.Time) bool{
		a.expireMic,
		a.expireMicTest,
		a.expireFollowUp,
		a.expireRepeat,
		a.expireReplies,
		a.expireWant,
	} {
		if expire(now) {
			a.changed()
		}
	}
	if a.isAutoUpdateDue(now) {
		a.autoUpdateNow.send()
	}
}
