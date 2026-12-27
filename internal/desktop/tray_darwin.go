// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"context"
	"errors"
	"log"
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	policyAccessory = 1 // in the menu bar, but not in the Dock
	terminateNow    = 1
	stateOn         = 1
	variableLength  = -1.0
	eventAppDefined = 15

	// Work that the user asked for, while the Mac may still go to sleep.
	activityUserInitiated = 0x00EFFFFF
)

type (
	cgPoint struct{ X, Y float64 }
	cgSize  struct{ Width, Height float64 }
)

// These are only used on the first thread.
var (
	tray        Tray
	statusItem  objc.ID
	statusMenu  objc.ID
	menuChoices []func() // by the tag of the menu's lines
)

var (
	selRunWork = objc.RegisterName("runWork:")
	selChoose  = objc.RegisterName("choose:")

	work = make(chan func(), 16) // for the first thread

	// appKit is AppKit's own objects and ours. Objective-C classes stay for good, so there is one of each.
	appKit = sync.OnceValues(loadAppKit)

	appKitDelegate objc.ID
)

// AppKit only works on the program's first thread, and only init is sure to run there.
//
//nolint:gochecknoinits // See above.
func init() { runtime.LockOSThread() }

func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }

func send(id objc.ID, method string, args ...any) objc.ID {
	return id.Send(objc.RegisterName(method), args...)
}

func nsString(s string) objc.ID { return send(class("NSString"), "stringWithUTF8String:", s) }

// hasMenuBar is whether someone is logged in to the screen. Without that, such as over SSH, AppKit
// ends the program.
func hasMenuBar() bool {
	lib, err := purego.Dlopen(
		"/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW|purego.RTLD_GLOBAL,
	)
	if err != nil {
		return false
	}
	var session func() uintptr
	purego.RegisterLibFunc(&session, lib, "CGSessionCopyCurrentDictionary")
	return session() != 0
}

// onFirst is whether this is the program's first thread. AppKit ends the program on any other.
func onFirst() bool {
	var isMain func() int32
	purego.RegisterLibFunc(&isMain, purego.RTLD_DEFAULT, "pthread_main_np")
	return isMain() != 0
}

// loadAppKit gives the shared NSApplication, with our delegate.
func loadAppKit() (objc.ID, error) {
	if _, err := purego.Dlopen(
		"/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL,
	); err != nil {
		return 0, err
	}
	delegate, err := objc.RegisterClass(
		"simcaddieDelegate", objc.GetClass("NSObject"), nil, nil, delegateMethods(),
	)
	if err != nil {
		return 0, err
	}
	app := send(class("NSApplication"), "sharedApplication")
	send(app, "setActivationPolicy:", policyAccessory)
	appKitDelegate = send(objc.ID(delegate), "new")
	send(app, "setDelegate:", appKitDelegate)
	return app, nil
}

// delegateMethods are what AppKit calls, always on the first thread. It must not wait there, or the icon
// freezes.
func delegateMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: selRunWork, Fn: func(objc.ID, objc.SEL, objc.ID) { runWork() }},
		{Cmd: selChoose, Fn: func(_ objc.ID, _ objc.SEL, line objc.ID) {
			go menuChoices[objc.Send[int](line, objc.RegisterName("tag"))]()
		}},
		{
			Cmd: objc.RegisterName("menuNeedsUpdate:"),
			Fn:  func(_ objc.ID, _ objc.SEL, menu objc.ID) { fillMenu(menu) },
		},
		{
			// Someone opened the app again. macOS does not start a second one.
			Cmd: objc.RegisterName("applicationShouldHandleReopen:hasVisibleWindows:"),
			Fn: func(objc.ID, objc.SEL, objc.ID, bool) bool {
				t := tray
				go t.open("status")
				return false
			},
		},
		{
			// Logging out. AppKit ends the program right after this.
			Cmd: objc.RegisterName("applicationShouldTerminate:"),
			Fn: func(objc.ID, objc.SEL, objc.ID) uint {
				tray.Quit()
				return terminateNow
			},
		},
	}
}

func runWork() {
	for {
		select {
		case f := <-work:
			f()
		default:
			return
		}
	}
}

// onAppKit runs f on the first thread soon, also while the menu is open.
func onAppKit(f func()) {
	work <- f
	send(appKitDelegate, "performSelectorOnMainThread:withObject:waitUntilDone:", selRunWork, objc.ID(0), false)
}

// RunTray shows the icon until ctx ends. It must be called on the program's first thread.
func RunTray(ctx context.Context, t Tray) {
	app, err := usableAppKit()
	if err != nil {
		log.Printf("menu bar: there is no icon, because %v", err)
		<-ctx.Done()
		return
	}
	pool := send(class("NSAutoreleasePool"), "new")
	defer send(pool, "drain")
	defer stayAwake()()

	shown := t.status()
	defer addStatusItem(t, shown)()
	go func() {
		t.watchStatus(ctx, shown, func(now trayStatus) { onAppKit(func() { showStatus(now) }) })
		onAppKit(func() { stop(app) })
	}()
	send(app, "run")
}

// usableAppKit gives the shared NSApplication, or why there cannot be one. Without these checks AppKit
// would end the program.
func usableAppKit() (objc.ID, error) {
	if !hasMenuBar() {
		return 0, errors.New("nobody is logged in to the screen")
	}
	if !onFirst() {
		return 0, errors.New("this is not the first thread")
	}
	return appKit()
}

// stayAwake keeps macOS from slowing down an app that has no window, or it would hear commands late.
func stayAwake() (letGo func()) {
	process := send(class("NSProcessInfo"), "processInfo")
	activity := send(send(process, "beginActivityWithOptions:reason:",
		uint64(activityUserInitiated), nsString("Listening for commands")), "retain")
	return func() {
		send(process, "endActivity:", activity)
		send(activity, "release")
	}
}

// addStatusItem puts the icon in the menu bar.
func addStatusItem(t Tray, now trayStatus) (remove func()) {
	tray = t
	statusMenu = send(class("NSMenu"), "new")
	send(statusMenu, "setAutoenablesItems:", false)
	send(statusMenu, "setDelegate:", appKitDelegate)
	bar := send(class("NSStatusBar"), "systemStatusBar")
	statusItem = send(send(bar, "statusItemWithLength:", variableLength), "retain")
	send(statusItem, "setMenu:", statusMenu) // opens on a click with either button
	showStatus(now)
	return func() {
		send(bar, "removeStatusItem:", statusItem)
		send(statusItem, "release")
		send(statusMenu, "release")
	}
}

// stop makes NSApplication's run return.
func stop(app objc.ID) {
	send(statusMenu, "cancelTracking")
	send(app, "stop:", objc.ID(0))
	// It only looks after the next event, so send it one that means nothing.
	event := send(class("NSEvent"),
		"otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:",
		uint(eventAppDefined), cgPoint{}, uint(0), 0.0, 0, objc.ID(0), int16(0), 0, 0)
	send(app, "postEvent:atStart:", event, true)
}

func showStatus(now trayStatus) {
	png := iconPNG(iconColors[now.icon])
	data := send(class("NSData"), "dataWithBytes:length:", &png[0], uint(len(png)))
	image := send(send(class("NSImage"), "alloc"), "initWithData:", data)
	send(image, "setSize:", cgSize{18, 18})
	button := send(statusItem, "button")
	send(button, "setImage:", image)
	send(button, "setToolTip:", nsString(now.tip))
	send(image, "release")
}

// fillMenu runs each time the menu opens.
func fillMenu(menu objc.ID) {
	send(menu, "removeAllItems")
	menuChoices = nil
	for i, line := range tray.menuLines() {
		menuChoices = append(menuChoices, line.choose)
		if line.text == "" {
			send(menu, "addItem:", send(class("NSMenuItem"), "separatorItem"))
			continue
		}
		item := send(menu, "addItemWithTitle:action:keyEquivalent:", nsString(line.text), selChoose, nsString(""))
		send(item, "setTarget:", appKitDelegate)
		send(item, "setTag:", i)
		send(item, "setEnabled:", line.choose != nil)
		if line.checked {
			send(item, "setState:", stateOn)
		}
	}
}
