// Copyright 2026 Dimitri Koshkin. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

//nolint:gosec // System calls need unsafe pointers.
package audio

import (
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const (
	systemObject = 1     // Core Audio's own object
	formatFloat  = 1 | 8 // kAudioFormatFlagIsFloat and IsPacked
	formatInt    = 4 | 8 // kAudioFormatFlagIsSignedInteger and IsPacked
	utf8         = 0x08000100
	assertionOn  = 255
	queueBuffers = 8
)

// Core Audio names its properties with four letters.
var (
	propDevices       = fourCC("dev#")
	propDefaultInput  = fourCC("dIn ")
	propDefaultOutput = fourCC("dOut")
	propStreams       = fourCC("stm#")
	propName          = fourCC("lnam")
	propUID           = fourCC("uid ")
	propHidden        = fourCC("hidn")
	propQueueDevice   = fourCC("aqcd")
	propQueueRunning  = fourCC("aqrn")
	scopeGlobal       = fourCC("glob")
	scopeInput        = fourCC("inpt")
	scopeOutput       = fourCC("outp")
	formatPCM         = fourCC("lpcm")
)

func fourCC(s string) uint32 {
	return uint32(s[0])<<24 | uint32(s[1])<<16 | uint32(s[2])<<8 | uint32(s[3])
}

type propertyAddress struct{ selector, scope, element uint32 }

// streamFormat is Apple's AudioStreamBasicDescription.
type streamFormat struct {
	sampleRate                                         float64
	formatID, flags, bytesPerPacket, framesPerPacket   uint32
	bytesPerFrame, channelsPerFrame, bitsPerChannel, _ uint32
}

// queueBuffer is the start of Apple's AudioQueueBuffer.
type queueBuffer struct {
	_    uint32 // the capacity
	data unsafe.Pointer
	size uint32
}

// These fail to compile if Go lays the structs out differently from Apple.
var (
	_ [40]byte = [unsafe.Sizeof(streamFormat{})]byte{}
	_ [16]byte = [unsafe.Offsetof(queueBuffer{}.size)]byte{}
)

// realMac calls Apple's frameworks.
type realMac struct {
	propertySize func(object uint32, a *propertyAddress, _ uint32, _ uintptr, size *uint32) int32
	property     func(object uint32, a *propertyAddress, _ uint32, _ uintptr, size *uint32, out unsafe.Pointer) int32

	queueNew     func(f *streamFormat, callback, user, loop, mode uintptr, flags uint32, queue *uintptr) int32
	queueNewOut  func(f *streamFormat, callback, user, loop, mode uintptr, flags uint32, queue *uintptr) int32
	queueGet     func(queue uintptr, property uint32, value unsafe.Pointer, size *uint32) int32
	queueSet     func(queue uintptr, property uint32, value unsafe.Pointer, size uint32) int32
	queueBuffer  func(queue uintptr, size uint32, buffer **queueBuffer) int32
	queueEnqueue func(queue uintptr, buffer *queueBuffer, _ uint32, _ uintptr) int32
	queueStart   func(queue, when uintptr) int32
	queueStop    func(queue uintptr, now bool) int32
	queueDispose func(queue uintptr, now bool) int32

	assertionNew  func(kind uintptr, level uint32, name uintptr, id *uint32) int32
	assertionFree func(id uint32) int32

	stringNew  func(_ uintptr, text string, encoding uint32) uintptr
	stringText func(s uintptr, out *byte, size int, encoding uint32) bool
	release    func(object uintptr)

	callback uintptr
	played   uintptr // the callback for a sound, which has nothing to do
	askOnce  sync.Once

	mu     sync.Mutex
	nextID uintptr
	hear   map[uintptr]func(samples []float32) // by the id that the callback gets
}

var apple = sync.OnceValues(loadMac)

func loadMac() (*realMac, error) {
	m := &realMac{hear: map[uintptr]func([]float32){}}
	for framework, funcs := range map[string]map[string]any{
		"CoreFoundation": {
			"CFStringCreateWithCString": &m.stringNew, "CFStringGetCString": &m.stringText, "CFRelease": &m.release,
		},
		"CoreAudio": {
			"AudioObjectGetPropertyDataSize": &m.propertySize, "AudioObjectGetPropertyData": &m.property,
		},
		"AudioToolbox": {
			"AudioQueueNewInput": &m.queueNew, "AudioQueueNewOutput": &m.queueNewOut,
			"AudioQueueGetProperty": &m.queueGet, "AudioQueueSetProperty": &m.queueSet,
			"AudioQueueAllocateBuffer": &m.queueBuffer, "AudioQueueEnqueueBuffer": &m.queueEnqueue,
			"AudioQueueStart": &m.queueStart, "AudioQueueStop": &m.queueStop, "AudioQueueDispose": &m.queueDispose,
		},
		"IOKit": {
			"IOPMAssertionCreateWithName": &m.assertionNew, "IOPMAssertionRelease": &m.assertionFree,
		},
		"AVFoundation": nil, // only its classes
	} {
		if err := loadFramework(framework, funcs); err != nil {
			return nil, err
		}
	}
	// purego never frees a callback, so there is one for every time a microphone is opened.
	m.callback = purego.NewCallback(m.onRecorded)
	m.played = purego.NewCallback(func(_, _, _ uintptr) {})
	return m, nil
}

// loadFramework points each function at the symbol it is listed under.
func loadFramework(name string, funcs map[string]any) error {
	lib, err := purego.Dlopen(
		"/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL,
	)
	if err != nil {
		return err
	}
	for symbol, f := range funcs {
		address, err := purego.Dlsym(lib, symbol)
		if err != nil {
			return fmt.Errorf("find %s: %w", symbol, err)
		}
		purego.RegisterFunc(f, address)
	}
	return nil
}

// onRecorded is called by Apple with a full buffer, and has it filled again.
func (m *realMac) onRecorded(id, queue uintptr, b *queueBuffer, _ uintptr, _ uint32, _ uintptr) {
	m.mu.Lock()
	hear := m.hear[id]
	m.mu.Unlock()
	if hear == nil {
		return // closing
	}
	if n := b.size / 4; n > 0 {
		hear(unsafe.Slice((*float32)(b.data), n))
	}
	m.queueEnqueue(queue, b, 0, 0)
}

// withString lends f an Apple string.
func (m *realMac) withString(text string, f func(s uintptr)) {
	s := m.stringNew(0, text, utf8)
	if s == 0 {
		return
	}
	defer m.release(s)
	f(s)
}

// onCaptureDevice lends f the class that knows about the permission, and what it calls audio.
func (m *realMac) onCaptureDevice(f func(class, audio objc.ID)) {
	runtime.LockOSThread() // a pool belongs to one thread
	defer runtime.UnlockOSThread()
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	defer pool.Send(objc.RegisterName("drain"))
	m.withString("soun", func(audio uintptr) { f(objc.ID(objc.GetClass("AVCaptureDevice")), objc.ID(audio)) })
}

func (m *realMac) permission() (p permission) {
	m.onCaptureDevice(func(class, audio objc.ID) {
		p = permission(objc.Send[int](class, objc.RegisterName("authorizationStatusForMediaType:"), audio))
	})
	return p
}

func (m *realMac) ask() {
	m.askOnce.Do(func() {
		m.onCaptureDevice(func(class, audio objc.ID) {
			// Record looks at the permission again later, so the answer itself is not needed.
			answered := objc.NewBlock(func(objc.Block, bool) {})
			class.Send(objc.RegisterName("requestAccessForMediaType:completionHandler:"), audio, answered)
		})
	})
}

// isApp: Finder starts an app from launchd, which is process 1. In a terminal, macOS asks for that.
func (m *realMac) isApp() bool {
	exe, err := os.Executable()
	return err == nil && strings.Contains(exe, ".app/Contents/MacOS/") && os.Getppid() == 1
}

func (m *realMac) number(object, selector uint32) (value uint32) {
	size := uint32(4)
	a := propertyAddress{selector, scopeGlobal, 0}
	if m.property(object, &a, 0, 0, &size, unsafe.Pointer(&value)) != 0 {
		return 0
	}
	return value
}

func (m *realMac) text(object, selector uint32) string {
	var s uintptr
	size := uint32(unsafe.Sizeof(s))
	a := propertyAddress{selector, scopeGlobal, 0}
	if m.property(object, &a, 0, 0, &size, unsafe.Pointer(&s)) != 0 || s == 0 {
		return ""
	}
	defer m.release(s)
	var out [512]byte
	if !m.stringText(s, &out[0], len(out), utf8) {
		return ""
	}
	text, _, _ := strings.Cut(string(out[:]), "\x00")
	return text
}

func (m *realMac) microphones() (mics []device, usual uint32) {
	return m.devices(scopeInput), m.number(systemObject, propDefaultInput)
}

func systemSpeaker() (speaker, error) { return apple() }

func (m *realMac) speakers() []device { return m.devices(scopeOutput) }

// devices has those with sound in one direction, without the hidden ones.
func (m *realMac) devices(scope uint32) (found []device) {
	var size uint32
	a := propertyAddress{propDevices, scopeGlobal, 0}
	if m.propertySize(systemObject, &a, 0, 0, &size) != 0 || size < 4 {
		return nil
	}
	ids := make([]uint32, size/4)
	if m.property(systemObject, &a, 0, 0, &size, unsafe.Pointer(&ids[0])) != 0 {
		return nil
	}
	for _, id := range ids[:size/4] { // one may just have been unplugged
		var streams uint32
		direction := propertyAddress{propStreams, scope, 0}
		if m.propertySize(id, &direction, 0, 0, &streams) != 0 || streams == 0 || m.number(id, propHidden) != 0 {
			continue
		}
		if d := (device{id, m.text(id, propUID), m.text(id, propName)}); d.uid != "" && d.name != "" {
			found = append(found, d)
		}
	}
	return found
}

func (m *realMac) open(uid string, hear func(samples []float32)) (shut func(), err error) {
	m.mu.Lock()
	m.nextID++
	id := m.nextID
	m.hear[id] = hear
	m.mu.Unlock()
	var queue uintptr
	shut = func() {
		m.mu.Lock()
		delete(m.hear, id)
		m.mu.Unlock()
		if queue != 0 {
			// Both wait for a callback that is still running, so this must not hold the lock.
			m.queueStop(queue, true)
			m.queueDispose(queue, true) // also frees the buffers
		}
	}
	if code := m.start(&queue, id, uid); code != 0 {
		shut()
		return nil, fmt.Errorf("The microphone could not start (%d)", code) //nolint:staticcheck // Shown as it is.
	}
	return shut, nil
}

// start gives Apple's error code, or 0.
func (m *realMac) start(queue *uintptr, id uintptr, uid string) int32 {
	format := streamFormat{
		sampleRate: micRate, formatID: formatPCM, flags: formatFloat, bytesPerPacket: 4, framesPerPacket: 1,
		bytesPerFrame: 4, channelsPerFrame: 1, bitsPerChannel: 32,
	}
	if code := m.queueNew(&format, m.callback, id, 0, 0, 0, queue); code != 0 {
		return code
	}
	if code := m.useDevice(*queue, uid); code != 0 {
		return code
	}
	for range queueBuffers {
		var buffer *queueBuffer
		if code := m.queueBuffer(*queue, micChunk*4, &buffer); code != 0 {
			return code
		}
		if code := m.queueEnqueue(*queue, buffer, 0, 0); code != 0 {
			return code
		}
	}
	return m.queueStart(*queue, 0)
}

func (m *realMac) useDevice(queue uintptr, uid string) int32 {
	code := int32(-1)
	m.withString(uid, func(s uintptr) {
		code = m.queueSet(queue, propQueueDevice, unsafe.Pointer(&s), uint32(unsafe.Sizeof(s)))
	})
	return code
}

func (m *realMac) keepAwake() (letGo func()) {
	var id uint32
	code := int32(-1)
	m.withString("PreventUserIdleSystemSleep", func(kind uintptr) {
		m.withString("Simcaddie is listening for commands", func(name uintptr) {
			code = m.assertionNew(kind, assertionOn, name, &id)
		})
	})
	if code != 0 {
		log.Printf("microphone: the Mac may go to sleep while listening (%d)", code)
		return func() {}
	}
	return func() { m.assertionFree(id) }
}

func (m *realMac) play(to *device, wav []byte) (playing func() bool, shut func(), err error) {
	var queue uintptr
	shut = func() {
		if queue != 0 {
			m.queueDispose(queue, true) // waits until macOS is done with it, and frees the buffer
		}
	}
	if code := m.startTone(&queue, to, wav[wavHeader:]); code != 0 {
		shut()
		return nil, nil, fmt.Errorf("the Mac could not play it (%d)", code)
	}
	started := false // macOS takes a moment to say that it is running
	playing = func() bool {
		var running uint32
		size := uint32(unsafe.Sizeof(running))
		if m.queueGet(queue, propQueueRunning, unsafe.Pointer(&running), &size) != 0 {
			return false
		}
		ended := started && running == 0
		started = started || running != 0
		return !ended
	}
	return playing, shut, nil
}

// startTone gives Apple's error code, or 0. The samples are copied.
func (m *realMac) startTone(queue *uintptr, to *device, samples []byte) int32 {
	format := streamFormat{
		sampleRate: toneRate, formatID: formatPCM, flags: formatInt, bytesPerPacket: 2, framesPerPacket: 1,
		bytesPerFrame: 2, channelsPerFrame: 1, bitsPerChannel: 16,
	}
	if code := m.queueNewOut(&format, m.played, 0, 0, 0, 0, queue); code != 0 {
		return code
	}
	if to != nil {
		if code := m.useDevice(*queue, to.uid); code != 0 {
			return code
		}
	}
	var buffer *queueBuffer
	if code := m.queueBuffer(*queue, uint32(len(samples)), &buffer); code != 0 {
		return code
	}
	copy(unsafe.Slice((*byte)(buffer.data), len(samples)), samples)
	buffer.size = uint32(len(samples))
	if code := m.queueEnqueue(*queue, buffer, 0, 0); code != 0 {
		return code
	}
	if code := m.queueStart(*queue, 0); code != 0 {
		return code
	}
	return m.queueStop(*queue, false) // once all of it is played
}
