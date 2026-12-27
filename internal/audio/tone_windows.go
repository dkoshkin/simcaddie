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
	format := waveFormat{
		Tag: 1, Channels: 1, SamplesPerSec: toneRate, AvgPerSec: toneRate * 2, BlockAlign: 2, Bits: 16,
	}
	var handle uintptr
	if r, _, _ := waveOutOpen.Call(
		uintptr(unsafe.Pointer(&handle)), id, uintptr(unsafe.Pointer(&format)), 0, 0, 0,
	); r != 0 {
		return nil, nil, waveError(r)
	}
	// Windows uses these from outside Go, so they must stay put until it is done.
	samples := wav[wavHeader:]
	header := &waveHeader{Data: (*int16)(unsafe.Pointer(&samples[0])), BufferLength: uint32(len(samples))}
	pin := &runtime.Pinner{}
	pin.Pin(&samples[0])
	pin.Pin(header)
	h, size := uintptr(unsafe.Pointer(header)), unsafe.Sizeof(*header)
	shut = func() {
		_, _, _ = waveOutReset.Call(handle)
		_, _, _ = waveOutUnprepare.Call(handle, h, size)
		_, _, _ = waveOutClose.Call(handle)
		pin.Unpin()
	}
	if r, _, _ := waveOutPrepare.Call(handle, h, size); r != 0 {
		shut()
		return nil, nil, waveError(r)
	}
	if r, _, _ := waveOutWrite.Call(handle, h, size); r != 0 {
		shut()
		return nil, nil, waveError(r)
	}
	return func() bool { return readFlags(header)&headerDone == 0 }, shut, nil
}
