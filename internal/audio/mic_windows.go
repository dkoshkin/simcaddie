// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build amd64 || arm64

//nolint:gosec // System calls need unsafe pointers.
package audio

import (
	"context"
	"errors"
	"fmt"
	"log"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/dkoshkin/simcaddie/internal/winapi"
)

var (
	winmm              = winapi.SystemDLL("winmm.dll")
	waveInGetNumDevs   = winmm.NewProc("waveInGetNumDevs")
	waveInGetDevCaps   = winmm.NewProc("waveInGetDevCapsW")
	waveInOpen         = winmm.NewProc("waveInOpen")
	waveInPrepare      = winmm.NewProc("waveInPrepareHeader")
	waveInUnprepare    = winmm.NewProc("waveInUnprepareHeader")
	waveInAddBuffer    = winmm.NewProc("waveInAddBuffer")
	waveInStart        = winmm.NewProc("waveInStart")
	waveInReset        = winmm.NewProc("waveInReset")
	waveInClose        = winmm.NewProc("waveInClose")
	waveInGetErrorText = winmm.NewProc("waveInGetErrorTextW")

	kernel32    = winapi.SystemDLL("kernel32.dll")
	createEvent = kernel32.NewProc("CreateEventW")
)

const (
	waveMapper    = 0xFFFFFFFF // the default microphone
	callbackEvent = 0x00050000
	headerDone    = 1
)

type waveInCaps struct {
	Mid, Pid      uint16
	DriverVersion uint32
	Name          [32]uint16
	Formats       uint32
	Channels      uint16
	Reserved      uint16
}

type waveFormat struct {
	Tag, Channels             uint16
	SamplesPerSec, AvgPerSec  uint32
	BlockAlign, Bits, CbExtra uint16
}

type waveHeader struct {
	Data          *int16
	BufferLength  uint32
	BytesRecorded uint32
	User          uintptr
	Flags         uint32
	Loops         uint32
	Next          uintptr
	Reserved      uintptr
}

// Mic is the PC's microphones, through Windows' waveIn API.
type Mic struct{}

// These fail to compile if Go lays the structs out differently from Windows.
var (
	_ [80]byte = [unsafe.Sizeof(waveInCaps{})]byte{}
	_ [48]byte = [unsafe.Sizeof(waveHeader{})]byte{}
	_ [16]byte = [unsafe.Offsetof(waveFormat{}.CbExtra)]byte{}
)

func waveError(code uintptr) error {
	var text [256]uint16
	_, _, _ = waveInGetErrorText.Call(code, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
	return fmt.Errorf("%s (%d)", syscall.UTF16ToString(text[:]), code)
}

// List names the microphones.
func (Mic) List() []string {
	names := []string{}
	n, _, _ := waveInGetNumDevs.Call()
	for i := range n {
		var caps waveInCaps
		if r, _, _ := waveInGetDevCaps.Call(i, uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps)); r == 0 {
			names = append(names, syscall.UTF16ToString(caps.Name[:]))
		}
	}
	return names
}

func (m Mic) find(name string) (uintptr, bool) {
	if name == "" {
		n, _, _ := waveInGetNumDevs.Call()
		return waveMapper, n > 0
	}
	for i, have := range m.List() {
		if have == name {
			return uintptr(i), true
		}
	}
	return 0, false
}

// Record passes on what a microphone hears until ctx is done, and then returns nil. The samples are
// only valid during the call. An empty name is the default microphone.
func (m Mic) Record(ctx context.Context, name string, heard func(rate int, samples []float32) error) error {
	id, ok := m.find(name)
	if !ok {
		if name == "" {
			return errors.New("No microphone found") //nolint:staticcheck // The page shows it as it is.
		}
		return fmt.Errorf("%s is unplugged", name)
	}
	const (
		rate    = 48000
		samples = rate / 20 // 50 ms
		count   = 8
	)
	event, _, err := createEvent.Call(0, 0, 0, 0)
	if event == 0 {
		return err
	}
	defer func() { _ = syscall.CloseHandle(syscall.Handle(event)) }()

	format := waveFormat{Tag: 1, Channels: 1, SamplesPerSec: rate, AvgPerSec: rate * 2, BlockAlign: 2, Bits: 16}
	var handle uintptr
	if r, _, _ := waveInOpen.Call(
		uintptr(unsafe.Pointer(&handle)),
		id,
		uintptr(unsafe.Pointer(&format)),
		event,
		0,
		callbackEvent,
	); r != 0 {
		return waveError(r)
	}
	// Windows writes into these from outside Go, so they must stay put until it is done.
	var pin runtime.Pinner
	defer pin.Unpin()
	headers := make([]waveHeader, count)
	buffers := make([]int16, count*samples)
	pin.Pin(&headers[0])
	pin.Pin(&buffers[0])
	size := unsafe.Sizeof(waveHeader{})
	defer func() {
		_, _, _ = waveInReset.Call(handle)
		for i := range headers {
			_, _, _ = waveInUnprepare.Call(handle, uintptr(unsafe.Pointer(&headers[i])), size)
		}
		_, _, _ = waveInClose.Call(handle)
	}()
	for i := range headers {
		headers[i] = waveHeader{Data: &buffers[i*samples], BufferLength: samples * 2}
		h := uintptr(unsafe.Pointer(&headers[i]))
		if r, _, _ := waveInPrepare.Call(handle, h, size); r != 0 {
			return waveError(r)
		}
		if r, _, _ := waveInAddBuffer.Call(handle, h, size); r != 0 {
			return waveError(r)
		}
	}
	if r, _, _ := waveInStart.Call(handle); r != 0 {
		return waveError(r)
	}
	log.Printf("microphone: listening to %q", name)

	next, last := 0, time.Now()
	chunk := make([]float32, samples)
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		_, _ = syscall.WaitForSingleObject(syscall.Handle(event), 250) // the flags say what is ready
		for readFlags(&headers[next])&headerDone != 0 {
			h := &headers[next]
			got := int(h.BytesRecorded / 2)
			for i := range got {
				chunk[i] = float32(buffers[next*samples+i]) / 32768
			}
			if got > 0 {
				if err := heard(rate, chunk[:got]); err != nil {
					return err
				}
				last = time.Now()
			}
			if r, _, _ := waveInAddBuffer.Call(handle, uintptr(unsafe.Pointer(h)), size); r != 0 {
				return waveError(r)
			}
			next = (next + 1) % count
		}
		if time.Since(last) > 3*time.Second {
			//nolint:staticcheck // The page shows it as it is.
			return errors.New("The microphone stopped sending sound")
		}
	}
}

// readFlags is a separate load each time: Windows changes the value behind Go's back.
func readFlags(h *waveHeader) uint32 { return atomic.LoadUint32(&h.Flags) }
