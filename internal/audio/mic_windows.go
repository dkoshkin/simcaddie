// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build amd64 || arm64

//nolint:gosec // System calls need unsafe pointers.
package audio

import (
	"context"
	"fmt"
	"log"
	"runtime"
	"sync/atomic"
	"syscall"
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
	headerSize    = unsafe.Sizeof(waveHeader{})

	micBufferCount = 8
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

// pcmFormat is 16-bit mono sound.
func pcmFormat(rate uint32) waveFormat {
	return waveFormat{Tag: 1, Channels: 1, SamplesPerSec: rate, AvgPerSec: rate * 2, BlockAlign: 2, Bits: 16}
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
func (Mic) List() []string { return deviceNames(microphones()) }

func microphones() []device {
	var found []device
	n, _, _ := waveInGetNumDevs.Call()
	for i := range n {
		var caps waveInCaps
		if r, _, _ := waveInGetDevCaps.Call(i, uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps)); r == 0 {
			found = append(found, device{id: uint32(i), name: syscall.UTF16ToString(caps.Name[:])})
		}
	}
	return found
}

// findMic gives what waveInOpen calls a microphone.
func findMic(name string) (id uintptr, err error) {
	if name != "" {
		mic, err := findDevice(microphones(), name)
		return uintptr(mic.id), err
	}
	if n, _, _ := waveInGetNumDevs.Call(); n == 0 {
		return 0, notFound(name)
	}
	return waveMapper, nil
}

// Record passes on what a microphone hears until ctx is done, and then returns nil. The samples are
// only valid during the call. An empty name is the default microphone.
func (Mic) Record(ctx context.Context, name string, heard func(rate int, samples []float32) error) error {
	id, err := findMic(name)
	if err != nil {
		return err
	}
	mic, err := openMic(id)
	if err != nil {
		return err
	}
	defer mic.close()
	log.Printf("microphone: listening to %q", name)
	return readBuffers(ctx, mic, heard)
}

// openedMic is a microphone that is recording. Windows writes into the headers and samples from outside
// Go, so they are pinned until it is closed.
type openedMic struct {
	event   syscall.Handle // Windows sets it when a buffer is full
	handle  uintptr        // 0 until it is open
	headers []waveHeader
	samples []int16 // of all buffers, one after another
	pin     runtime.Pinner
}

// openMic starts recording. After it, close has to be called.
func openMic(id uintptr) (*openedMic, error) {
	event, _, err := createEvent.Call(0, 0, 0, 0)
	if event == 0 {
		return nil, err
	}
	m := &openedMic{
		event:   syscall.Handle(event),
		headers: make([]waveHeader, micBufferCount),
		samples: make([]int16, micBufferCount*micChunk),
	}
	m.pin.Pin(&m.headers[0])
	m.pin.Pin(&m.samples[0])
	if err := m.start(id); err != nil {
		m.close()
		return nil, err
	}
	return m, nil
}

func (m *openedMic) start(id uintptr) error {
	format := pcmFormat(micRate)
	var handle uintptr
	if r, _, _ := waveInOpen.Call(
		uintptr(unsafe.Pointer(&handle)),
		id,
		uintptr(unsafe.Pointer(&format)),
		uintptr(m.event),
		0,
		callbackEvent,
	); r != 0 {
		return waveError(r)
	}
	m.handle = handle
	for i := range m.headers {
		m.headers[i] = waveHeader{Data: &m.samples[i*micChunk], BufferLength: micChunk * 2}
		if r, _, _ := waveInPrepare.Call(m.handle, m.header(i), headerSize); r != 0 {
			return waveError(r)
		}
		if err := m.reuse(i); err != nil {
			return err
		}
	}
	if r, _, _ := waveInStart.Call(m.handle); r != 0 {
		return waveError(r)
	}
	return nil
}

func (m *openedMic) close() {
	if m.handle != 0 {
		_, _, _ = waveInReset.Call(m.handle)
		for i := range m.headers {
			_, _, _ = waveInUnprepare.Call(m.handle, m.header(i), headerSize)
		}
		_, _, _ = waveInClose.Call(m.handle)
	}
	m.pin.Unpin()
	_ = syscall.CloseHandle(m.event)
}

// header is the address of a header, which stays the same because it is pinned.
func (m *openedMic) header(i int) uintptr { return uintptr(unsafe.Pointer(&m.headers[i])) }

func (m *openedMic) count() int { return len(m.headers) }

func (m *openedMic) wait() { _, _ = syscall.WaitForSingleObject(m.event, 250) } // the flags say what is ready

func (m *openedMic) recorded(i int) (samples []int16, isFull bool) {
	h := &m.headers[i]
	if readFlags(h)&headerDone == 0 {
		return nil, false
	}
	from := i * micChunk
	return m.samples[from : from+int(h.BytesRecorded/2)], true
}

func (m *openedMic) reuse(i int) error {
	if r, _, _ := waveInAddBuffer.Call(m.handle, m.header(i), headerSize); r != 0 {
		return waveError(r)
	}
	return nil
}

// readFlags is a separate load each time: Windows changes the value behind Go's back.
func readFlags(h *waveHeader) uint32 { return atomic.LoadUint32(&h.Flags) }
