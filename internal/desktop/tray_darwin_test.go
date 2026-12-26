// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
)

// onFirstThread has work for the first thread, which is the only one that AppKit works on.
var onFirstThread = make(chan func())

func TestMain(m *testing.M) {
	code := make(chan int)
	go func() { code <- m.Run() }()
	for {
		select {
		case f := <-onFirstThread:
			f()
		case c := <-code:
			os.Exit(c)
		}
	}
}

// startTray shows a real icon. The channel closes when RunTray returns.
func startTray(ctx context.Context, t *testing.T, tray Tray) <-chan struct{} {
	t.Helper()
	if !hasMenuBar() {
		t.Skip("nobody is logged in to this Mac's screen")
	}
	loaded, done := make(chan error), make(chan struct{})
	onFirstThread <- func() {
		_, err := appKit()
		loaded <- err // onAppKit works from here on
		if err != nil {
			return
		}
		defer close(done)
		RunTray(ctx, tray)
	}
	if err := <-loaded; err != nil {
		t.Fatal(err)
	}
	return done
}

func wait(t *testing.T, what string, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: took too long", what)
	}
}

func TestTrayQuit(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := startTray(ctx, t, Tray{App: &fakeApp{icon: Good}, Quit: cancel})
	onAppKit(func() {
		menu := statusMenu
		appKitDelegate.Send(objc.RegisterName("menuNeedsUpdate:"), menu) // as when it opens
		last := objc.Send[int](menu, objc.RegisterName("numberOfItems")) - 1
		menu.Send(objc.RegisterName("performActionForItemAtIndex:"), last)
	})
	wait(t, "quit", done)
	if ctx.Err() == nil {
		t.Error("the app was not asked to quit")
	}
}

func TestReopen(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	opened := make(chan string, 1)
	done := startTray(ctx, t, Tray{
		App: &fakeApp{}, URL: appURL, Quit: cancel,
		openURL: func(url string) error { opened <- url; return nil },
	})
	onAppKit(func() {
		app := objc.ID(objc.GetClass("NSApplication")).Send(objc.RegisterName("sharedApplication"))
		app.Send(objc.RegisterName("delegate")).
			Send(objc.RegisterName("applicationShouldHandleReopen:hasVisibleWindows:"), app, false)
	})
	select {
	case url := <-opened:
		if url != statusPage {
			t.Errorf("opened %q", url)
		}
	case <-time.After(10 * time.Second):
		t.Error("the page was not opened")
	}
	cancel() // as Ctrl+C does
	wait(t, "stop", done)
}

func TestLeftClick(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	opened := make(chan string, 1)
	done := startTray(ctx, t, Tray{
		App: &fakeApp{}, URL: appURL, Quit: cancel,
		openURL: func(url string) error { opened <- url; return nil },
	})
	onAppKit(func() { send(send(statusItem, "button"), "performClick:", objc.ID(0)) })
	select {
	case url := <-opened:
		if url != statusPage {
			t.Errorf("opened %q", url)
		}
	case <-time.After(10 * time.Second):
		t.Error("the page was not opened")
	}
	cancel()
	wait(t, "stop", done)
}

func TestRightClick(t *testing.T) {
	for name, click := range map[string][2]uint{"right": {eventRightMouseUp, 0}, "control": {2, controlKey}} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := startTray(ctx, t, Tray{
				App: &fakeApp{}, Quit: cancel,
				openURL: func(url string) error { t.Errorf("opened %q", url); return nil },
			})
			onAppKit(func() { menuChoices = nil })
			onAppKit(func() { clicked(click[0], click[1]) }) // returns when the menu closes
			isOpen := func() bool {
				open := make(chan bool, 1)
				onAppKit(func() { open <- len(menuChoices) > 0 })
				return <-open
			}
			for end := time.Now().Add(5 * time.Second); !isOpen(); time.Sleep(20 * time.Millisecond) {
				if time.Now().After(end) {
					t.Fatal("the menu did not open")
				}
			}
			cancel() // also closes the menu
			wait(t, "stop", done)
		})
	}
}
