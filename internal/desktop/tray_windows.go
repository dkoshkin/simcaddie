// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build amd64 || arm64

//nolint:gosec // System calls need unsafe pointers.
package desktop

import (
	"context"
	"log"
	"runtime"
	"syscall"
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

// winTray is the icon and the hidden window that Windows tells about clicks on it.
type winTray struct {
	Tray
	window         uintptr
	icon           notifyIcon
	images         map[Icon]uintptr
	taskbarCreated uintptr // the message for that
}

// RunTray shows the icon until ctx ends. Its window and menu must stay on one thread.
func RunTray(ctx context.Context, tray Tray) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t := newWinTray(tray)
	t.openWindow()
	if t.window == 0 {
		log.Print("tray: could not create a window; use the web page instead")
		<-ctx.Done()
		return
	}
	// When starting with Windows, the taskbar may not exist yet; TaskbarCreated follows.
	if !t.show(nimAdd) {
		log.Print("tray: waiting for the taskbar")
	}
	defer func() { _, _, _ = shellNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(&t.icon))) }()

	go func() {
		// Only the window's own thread may change the icon.
		t.watchStatus(ctx, trayStatus{}, func(trayStatus) { _, _, _ = postMessage.Call(t.window, wmRefresh, 0, 0) })
		_, _, _ = postMessage.Call(t.window, wmClose, 0, 0)
	}()
	runMessages()
}

func newWinTray(tray Tray) *winTray {
	t := &winTray{
		Tray:   tray,
		icon:   notifyIcon{ID: 1, Flags: nifMessage | nifIcon | nifTip, CallbackMessage: wmTray},
		images: map[Icon]uintptr{},
	}
	t.icon.Size = uint32(unsafe.Sizeof(t.icon))
	for kind, c := range iconColors {
		data := iconPNG(c)
		t.images[kind], _, _ = createIcon.Call(
			uintptr(unsafe.Pointer(&data[0])),
			uintptr(len(data)),
			1,
			0x00030000,
			32,
			32,
			0,
		)
	}
	t.taskbarCreated, _, _ = registerWindowMsg.Call(uintptr(unsafe.Pointer(utf16("TaskbarCreated"))))
	return t
}

// openWindow leaves window at 0 when Windows does not allow it.
func (t *winTray) openWindow() {
	class := wndClass{WndProc: syscall.NewCallback(t.onMessage), ClassName: utf16("simcaddieTray")}
	class.Size = uint32(unsafe.Sizeof(class))
	_, _, _ = registerClass.Call(uintptr(unsafe.Pointer(&class)))
	t.window, _, _ = createWindow.Call(
		0,
		uintptr(unsafe.Pointer(class.ClassName)),
		uintptr(unsafe.Pointer(utf16("simcaddie"))),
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
}

// onMessage is what Windows calls for everything that happens to the window.
func (t *winTray) onMessage(window, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmTray:
		if click := lParam & 0xffff; click == wmLButtonUp || click == wmRButtonUp {
			t.showMenu(window)
		}
	case wmRefresh:
		t.show(nimModify)
	case t.taskbarCreated: // Explorer restarted and forgot our icon
		t.show(nimAdd)
	case wmClose, wmDestroy:
		_, _, _ = postQuitMessage.Call(0)
	default:
		r, _, _ := defWindowProc.Call(window, msg, wParam, lParam)
		return r
	}
	return 0
}

// show adds or changes the icon, and says whether that worked.
func (t *winTray) show(operation uintptr) bool {
	now := t.status()
	t.icon.Wnd, t.icon.Icon, t.icon.Tip = t.window, t.images[now.icon], [128]uint16{}
	text, _ := syscall.UTF16FromString(now.tip)
	copy(t.icon.Tip[:len(t.icon.Tip)-1], text)
	r, _, _ := shellNotifyIcon.Call(operation, uintptr(unsafe.Pointer(&t.icon)))
	return r != 0
}

// runMessages passes on this thread's messages until the window closes.
func runMessages() {
	var m winMsg
	for {
		r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		_, _, _ = dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s) // only fails for text with a zero in it
	return p
}

// showMenu shows the menu where the mouse is, and does what is chosen.
func (t *winTray) showMenu(window uintptr) {
	menu, _, _ := createPopupMenu.Call()
	if menu == 0 {
		return
	}
	defer func() { _, _, _ = destroyMenu.Call(menu) }()
	lines := t.menuLines()
	for i, line := range lines {
		var flags uintptr
		switch {
		case line.text == "":
			flags = mfDivider
		case line.choose == nil:
			flags = mfGrayed
		case line.checked:
			flags = mfChecked
		}
		_, _, _ = appendMenu.Call(
			menu,
			flags,
			uintptr(i+1),
			uintptr(unsafe.Pointer(utf16(line.text))),
		) // 0 is for no choice
	}

	var at point
	_, _, _ = getCursorPos.Call(uintptr(unsafe.Pointer(&at)))
	_, _, _ = setForegroundWindow.Call(window) // or the menu stays open when you click elsewhere
	choice, _, _ := trackPopupMenu.Call(menu, tpmReturnCmd|tpmRightButton, uintptr(at.X), uintptr(at.Y), 0, window, 0)
	_, _, _ = postMessage.Call(window, wmNull, 0, 0)
	if i := int(choice) - 1; i >= 0 && i < len(lines) && lines[i].choose != nil {
		lines[i].choose()
	}
}
