// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//go:build amd64 || arm64

//nolint:gosec // System calls need unsafe pointers.
package audio

import (
	"runtime"
	"syscall"
	"unsafe"
)

var (
	waveOutGetNumDevs = winmm.NewProc("waveOutGetNumDevs")
	waveOutGetDevCaps = winmm.NewProc("waveOutGetDevCapsW")
	waveOutOpen       = winmm.NewProc("waveOutOpen")
	waveOutPrepare    = winmm.NewProc("waveOutPrepareHeader")
	waveOutUnprepare  = winmm.NewProc("waveOutUnprepareHeader")
	waveOutWrite      = winmm.NewProc("waveOutWrite")
	waveOutReset      = winmm.NewProc("waveOutReset")
	waveOutClose      = winmm.NewProc("waveOutClose")
)

type waveOutCaps struct {
	Mid, Pid      uint16
	DriverVersion uint32
	Name          [32]uint16
	Formats       uint32
	Channels      uint16
	Reserved      uint16
	Support       uint32
}

// This fails to compile if Go lays the struct out differently from Windows.
var _ [84]byte = [unsafe.Sizeof(waveOutCaps{})]byte{}

// device is a speaker. Its id is its place in Windows' list.
type device struct {
	id   uint32
	name string
}

// winSpeaker plays through Windows' waveOut API.
type winSpeaker struct{}

func systemSpeaker() (speaker, error) { return winSpeaker{}, nil }

func (winSpeaker) speakers() []device {
	var found []device
	n, _, _ := waveOutGetNumDevs.Call()
	for i := range n {
		var caps waveOutCaps
		if r, _, _ := waveOutGetDevCaps.Call(i, uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps)); r == 0 {
			found = append(found, device{id: uint32(i), name: syscall.UTF16ToString(caps.Name[:])})
		}
	}
	return found
}

func (winSpeaker) play(to *device, wav []byte) (playing func() bool, shut func(), err error) {
	id := uintptr(waveMapper) // the default device
	if to != nil {
		id = uintptr(to.id)
	}
	format := pcmFormat(toneRate)
	var handle uintptr
	if r, _, _ := waveOutOpen.Call(
		uintptr(unsafe.Pointer(&handle)), id, uintptr(unsafe.Pointer(&format)), 0, 0, 0,
	); r != 0 {
		return nil, nil, waveError(r)
	}
	s := newOpenedSpeaker(handle, wav[wavHeader:])
	if err := s.start(); err != nil {
		s.close()
		return nil, nil, err
	}
	return s.isPlaying, s.close, nil
}

// openedSpeaker is playing one sound. Windows uses the header and the samples from outside Go, so they
// are pinned until it is closed.
type openedSpeaker struct {
	handle uintptr
	header *waveHeader
	pin    runtime.Pinner
}

func newOpenedSpeaker(handle uintptr, samples []byte) *openedSpeaker {
	s := &openedSpeaker{
		handle: handle,
		header: &waveHeader{Data: (*int16)(unsafe.Pointer(&samples[0])), BufferLength: uint32(len(samples))},
	}
	s.pin.Pin(&samples[0])
	s.pin.Pin(s.header)
	return s
}

func (s *openedSpeaker) start() error {
	if r, _, _ := waveOutPrepare.Call(s.handle, uintptr(unsafe.Pointer(s.header)), headerSize); r != 0 {
		return waveError(r)
	}
	if r, _, _ := waveOutWrite.Call(s.handle, uintptr(unsafe.Pointer(s.header)), headerSize); r != 0 {
		return waveError(r)
	}
	return nil
}

func (s *openedSpeaker) isPlaying() bool { return readFlags(s.header)&headerDone == 0 }

// close also ends a sound that is still playing.
func (s *openedSpeaker) close() {
	_, _, _ = waveOutReset.Call(s.handle)
	_, _, _ = waveOutUnprepare.Call(s.handle, uintptr(unsafe.Pointer(s.header)), headerSize)
	_, _, _ = waveOutClose.Call(s.handle)
	s.pin.Unpin()
}
