// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build amd64 || arm64

//nolint:gosec // System calls need unsafe pointers.
package desktop

import (
	"context"
	"image/color"
	"log"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/dkoshkin/simcaddie/internal/winapi"
)

// The icon next to the clock.
var (
	user32              = winapi.SystemDLL("user32.dll")
	registerClass       = user32.NewProc("RegisterClassExW")
	createWindow        = user32.NewProc("CreateWindowExW")
	defWindowProc       = user32.NewProc("DefWindowProcW")
	getMessage          = user32.NewProc("GetMessageW")
	dispatchMessage     = user32.NewProc("DispatchMessageW")
	postMessage         = user32.NewProc("PostMessageW")
	postQuitMessage     = user32.NewProc("PostQuitMessage")
	registerWindowMsg   = user32.NewProc("RegisterWindowMessageW")
	createIcon          = user32.NewProc("CreateIconFromResourceEx")
	createPopupMenu     = user32.NewProc("CreatePopupMenu")
	appendMenu          = user32.NewProc("AppendMenuW")
	trackPopupMenu      = user32.NewProc("TrackPopupMenu")
	destroyMenu         = user32.NewProc("DestroyMenu")
	getCursorPos        = user32.NewProc("GetCursorPos")
	setForegroundWindow = user32.NewProc("SetForegroundWindow")

	shell32         = winapi.SystemDLL("shell32.dll")
	shellNotifyIcon = shell32.NewProc("Shell_NotifyIconW")
)

const (
	wmClose, wmDestroy, wmNull     = 0x0010, 0x0002, 0
	wmLButtonUp, wmRButtonUp       = 0x0202, 0x0205
	wmTray, wmRefresh              = 0x8001, 0x8002 // WM_APP + 1, + 2
	nimAdd, nimModify, nimDelete   = 0, 1, 2
	nifMessage, nifIcon, nifTip    = 1, 2, 4
	mfGrayed, mfChecked, mfDivider = 0x1, 0x8, 0x800
	tpmReturnCmd, tpmRightButton   = 0x100, 0x2

	menuStatus = 1 + iota
	menuCommands
	menuPause
	menuStartup
	menuQuit
)

type wndClass struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSm                             uintptr
}

type notifyIcon struct {
	Size             uint32
	Wnd              uintptr
	ID, Flags        uint32
	CallbackMessage  uint32
	Icon             uintptr
	Tip              [128]uint16
	State, StateMask uint32
	Info             [256]uint16
	Version          uint32
	InfoTitle        [64]uint16
	InfoFlags        uint32
	GUID             [16]byte
	BalloonIcon      uintptr
}

type point struct{ X, Y int32 }

type winMsg struct {
	Wnd            uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             point
	Private        uint32
}

// These fail to compile if Go lays the structs out differently from Windows.
var (
	_ [80]byte  = [unsafe.Sizeof(wndClass{})]byte{}
	_ [976]byte = [unsafe.Sizeof(notifyIcon{})]byte{}
	_ [48]byte  = [unsafe.Sizeof(winMsg{})]byte{}
)

// RunTray shows the icon until ctx ends. Its window and menu must stay on one thread.
func RunTray(ctx context.Context, t Tray) {
	go renameStartup()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	utf16 := func(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

	icons := map[Icon]uintptr{}
	for kind, c := range map[Icon]color.RGBA{
		Good: {0xc9, 0xff, 0x4a, 255}, Idle: {0x8d, 0x93, 0x85, 255}, Problem: {0xff, 0xb4, 0x5c, 255},
	} {
		data := iconPNG(c)
		icons[kind], _, _ = createIcon.Call(
			uintptr(unsafe.Pointer(&data[0])),
			uintptr(len(data)),
			1,
			0x00030000,
			32,
			32,
			0,
		)
	}
	taskbarCreated, _, _ := registerWindowMsg.Call(uintptr(unsafe.Pointer(utf16("TaskbarCreated"))))

	var wnd uintptr
	icon := notifyIcon{ID: 1, Flags: nifMessage | nifIcon | nifTip, CallbackMessage: wmTray}
	icon.Size = uint32(unsafe.Sizeof(icon))
	show := func(op uintptr) bool {
		tip, kind := t.App.TrayStatus()
		icon.Wnd, icon.Icon, icon.Tip = wnd, icons[kind], [128]uint16{}
		text, _ := syscall.UTF16FromString(tip)
		copy(icon.Tip[:len(icon.Tip)-1], text)
		r, _, _ := shellNotifyIcon.Call(op, uintptr(unsafe.Pointer(&icon)))
		return r != 0
	}
	open := func(page string) {
		if err := OpenBrowser(t.URL + page); err != nil {
			log.Printf("open page: %v", err)
		}
	}
	proc := syscall.NewCallback(func(h, msg, wp, lp uintptr) uintptr {
		switch msg {
		case wmTray:
			switch lp & 0xffff {
			case wmLButtonUp:
				open("#/status")
			case wmRButtonUp:
				t.menu(h, open)
			}
			return 0
		case wmRefresh:
			show(nimModify)
			return 0
		case taskbarCreated: // Explorer restarted and forgot our icon
			show(nimAdd)
			return 0
		case wmClose, wmDestroy:
			_, _, _ = postQuitMessage.Call(0)
			return 0
		}
		r, _, _ := defWindowProc.Call(h, msg, wp, lp)
		return r
	})
	class := wndClass{WndProc: proc, ClassName: utf16("SimCaddieTray")}
	class.Size = uint32(unsafe.Sizeof(class))
	_, _, _ = registerClass.Call(uintptr(unsafe.Pointer(&class)))
	wnd, _, _ = createWindow.Call(
		0,
		uintptr(unsafe.Pointer(class.ClassName)),
		uintptr(unsafe.Pointer(utf16("SimCaddie"))),
		0,
		0,
		0,
		0,
		0,
		0,
		0,
		0,
		0,
	)
	if wnd == 0 {
		log.Print("tray: could not create a window; use the web page instead")
		<-ctx.Done()
		return
	}
	// When starting with Windows, the taskbar may not exist yet; TaskbarCreated follows.
	if !show(nimAdd) {
		log.Print("tray: waiting for the taskbar")
	}
	defer func() { _, _, _ = shellNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(&icon))) }()

	go func() {
		var lastTip string
		var lastKind Icon
		for {
			select {
			case <-ctx.Done():
				_, _, _ = postMessage.Call(wnd, wmClose, 0, 0)
				return
			case <-time.After(300 * time.Millisecond):
				if tip, kind := t.App.TrayStatus(); tip != lastTip || kind != lastKind {
					lastTip, lastKind = tip, kind
					_, _, _ = postMessage.Call(wnd, wmRefresh, 0, 0)
				}
			}
		}
	}()
	var m winMsg
	for {
		r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		_, _, _ = dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (t Tray) menu(wnd uintptr, open func(string)) {
	menu, _, _ := createPopupMenu.Call()
	if menu == 0 {
		return
	}
	defer func() { _, _, _ = destroyMenu.Call(menu) }()
	add := func(flags, id uintptr, text string) {
		p, _ := syscall.UTF16PtrFromString(text)
		_, _, _ = appendMenu.Call(menu, flags, id, uintptr(unsafe.Pointer(p)))
	}
	check := func(on bool) uintptr {
		if on {
			return mfChecked
		}
		return 0
	}
	tip, _ := t.App.TrayStatus()
	paused := t.App.Paused()
	startup := startsWithWindows()
	add(mfGrayed, 0, tip)
	add(mfDivider, 0, "")
	add(0, menuStatus, "Open status")
	add(0, menuCommands, "Commands")
	add(check(paused), menuPause, "Pause")
	add(check(startup), menuStartup, "Start with Windows")
	add(mfDivider, 0, "")
	add(0, menuQuit, "Quit")

	var at point
	_, _, _ = getCursorPos.Call(uintptr(unsafe.Pointer(&at)))
	_, _, _ = setForegroundWindow.Call(wnd) // or the menu stays open when you click elsewhere
	choice, _, _ := trackPopupMenu.Call(menu, tpmReturnCmd|tpmRightButton, uintptr(at.X), uintptr(at.Y), 0, wnd, 0)
	_, _, _ = postMessage.Call(wnd, wmNull, 0, 0)
	switch choice {
	case menuStatus:
		open("#/status")
	case menuCommands:
		open("#/commands")
	case menuPause:
		t.App.SetPaused(!paused)
	case menuStartup:
		if err := setStartsWithWindows(!startup); err != nil {
			log.Printf("start with Windows: %v", err)
		}
	case menuQuit:
		t.Quit()
	}
}
