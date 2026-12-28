// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build amd64 || arm64

//nolint:gosec // System calls need unsafe pointers.
package keys

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"

	"github.com/dkoshkin/simcaddie/internal/winapi"
)

var (
	user32              = winapi.SystemDLL("user32.dll")
	enumWindows         = user32.NewProc("EnumWindows")
	isWindowVisible     = user32.NewProc("IsWindowVisible")
	getWindowText       = user32.NewProc("GetWindowTextW")
	getForegroundWindow = user32.NewProc("GetForegroundWindow")
	isIconic            = user32.NewProc("IsIconic")
	setForegroundWindow = user32.NewProc("SetForegroundWindow")
	showWindow          = user32.NewProc("ShowWindow")
	sendInput           = user32.NewProc("SendInput")
)

const (
	inputKeyboard                      = 1
	keyExtended, keyUp, keyScan uint32 = 1, 2, 8
	swRestore                          = 9
)

// keyInput is Windows' INPUT with a KEYBDINPUT inside.
type keyInput struct {
	Type  uint32
	_     uint32
	Vk    uint16
	Scan  uint16
	Flags uint32
	Time  uint32
	Extra uintptr
	_     [8]byte // the mouse version is larger
}

var _ [40]byte = [unsafe.Sizeof(keyInput{})]byte{}

// listed is filled by enumProc, which can only be made once.
var listed struct {
	sync.Mutex
	windows []window
}

var enumProc = sync.OnceValue(func() uintptr {
	return syscall.NewCallback(func(h, _ uintptr) uintptr {
		if visible, _, _ := isWindowVisible.Call(h); visible != 0 {
			var text [256]uint16
			_, _, _ = getWindowText.Call(h, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
			listed.windows = append(listed.windows, window{h, syscall.UTF16ToString(text[:])})
		}
		return 1
	})
})

// Press sends a shortcut to Pureplay, and never to any other window.
func Press(key string) error { return press(winScreen{}, key) }

// winScreen is the real screen and keyboard.
type winScreen struct{}

func (winScreen) windows() []window {
	listed.Lock()
	defer listed.Unlock()
	listed.windows = nil
	_, _, _ = enumWindows.Call(enumProc(), 0)
	return listed.windows
}

func (winScreen) isFront(handle uintptr) bool {
	front, _, _ := getForegroundWindow.Call()
	return front == handle
}

func (winScreen) bringToFront(handle uintptr) {
	// Windows lets a program change the front window just after it sends input. This
	// input is a mouse move of nothing.
	var nothing [40]byte
	_, _, _ = sendInput.Call(1, uintptr(unsafe.Pointer(&nothing[0])), unsafe.Sizeof(nothing))
	if minimized, _, _ := isIconic.Call(handle); minimized != 0 {
		_, _, _ = showWindow.Call(handle, swRestore)
	}
	_, _, _ = setForegroundWindow.Call(handle)
}

func (winScreen) send(k scanKey, up bool) error {
	in := keyInput{Type: inputKeyboard, Scan: k.code, Flags: keyScan}
	if k.extended {
		in.Flags |= keyExtended
	}
	if up {
		in.Flags |= keyUp
	}
	if n, _, err := sendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in)); n != 1 {
		//nolint:staticcheck // It is a name.
		return fmt.Errorf("Windows did not accept the key: %w", err)
	}
	return nil
}
