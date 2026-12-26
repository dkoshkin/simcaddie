<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# Mac microphone

## Goal

On a Mac, SimCaddie reads the microphone itself, as it does on Windows. The web page can then be closed while playing.

## Needs first

SimCaddie as a `SimCaddie.app` that is opened from Finder, in a spec of its own. macOS gives the microphone permission
to an app. The bare program of today opens in Terminal when it is double-clicked, so macOS would ask about Terminal
instead of SimCaddie. The `.app` needs:

- An `Info.plist` with a bundle ID and the reason for using the microphone (`NSMicrophoneUsageDescription`).
- A way to quit and to open the page again, because there is no Terminal window for Ctrl+C.
- A decision on signing. Without an Apple Developer ID, macOS blocks the first start, and may ask for the microphone
  again after each update.

## Non-goals

- Sounds, a menu bar icon, start at login and key presses on Mac.
- Packaging the `.app` itself. See "Needs first".
- Keeping the screen on.
- Removing the web page's microphone. It stays as a choice, as on Windows.
- Linux, which keeps using the web page.
- Noise suppression, or any other change to the audio.

## What you say

Nothing new. No phrases are added.

## Behavior

Settings shows the same choices as on Windows: "Default microphone", each microphone by name, and "Use this web page's
microphone". The level bars, the last 15 seconds and the silence warning work as they do now.

| Case | What happens |
| --- | --- |
| First start | Listening starts right away, so macOS asks to allow the microphone for SimCaddie |
| Not answered yet | The status says "Allow the microphone when macOS asks". Listening starts once it is allowed |
| Refused, or blocked by a policy | The status says "Allow the microphone for SimCaddie in System Settings > Privacy & Security > Microphone" |
| Allowed later | SimCaddie tries every 3 seconds, as now. macOS may want SimCaddie to be restarted first |
| Chosen microphone unplugged | "Headset is unplugged". Listening starts again when it is back. It does not switch to another one |
| No microphone at all | "No microphone found" |
| Default microphone changed in macOS | Listening moves to the new one without a restart |
| No audio for 3 seconds, such as after sleep | "The microphone stopped sending sound", then it is opened again |
| Web page's microphone chosen | The Mac's microphone is closed, and macOS' orange dot goes away |
| Paused with "go to sleep" | The microphone stays open, because it has to hear "wake up" |
| Left alone while listening | The Mac does not go to sleep by itself. The screen still can. Closing the lid or choosing Sleep still works |
| Started from a terminal, such as in development | macOS asks about that terminal instead. The refused message then says "the app you started SimCaddie from" instead of "SimCaddie" |

macOS gives silence, not an error, when the microphone is refused. The permission therefore has to be asked for
explicitly, and not guessed from the audio.

Golf rules, the wake word and the Pureplay connection are not touched. Audio still never leaves the computer.

## Pureplay

Not used.

## Settings

No new fields. `mic.name` and `mic.browser` get the same meaning on Mac as on Windows.

An existing Mac `config.json` has an empty `mic`, because the Mac page kept its choice in the browser. After upgrading,
SimCaddie therefore uses the default microphone itself. A different microphone chosen earlier on the page has to be
chosen again.

## How

- `internal/audio/mic_darwin.go` gets a `Mic` with the `List` and `Record` that `app.Microphone` needs, and
  `cmd/simcaddie` uses it on Mac. The app's own microphone code should not need to change, other than names and
  comments that say "windows".
- It calls Apple's frameworks through purego, which is already a dependency: Core Audio to list the microphones, Audio
  Queue Services to record, and AVFoundation for the permission. The build stays `CGO_ENABLED=0` and one file.
- It asks for 48 kHz mono, as on Windows, and lets Audio Queue Services convert.
- Audio arrives on a thread of Apple's. The callback only copies it and returns. `heard` runs on `Record`'s own
  goroutine, so a slow app cannot hold up the audio system.
- purego never frees a callback, so one is made for the whole program, not one for each time a microphone is opened.
- While `Record` has a microphone open, it holds a macOS power assertion (`PreventUserIdleSystemSleep`, from IOKit). It
  lets go when the microphone closes, and macOS drops it if SimCaddie crashes.
- `Record` returns only after the queue is stopped and no callback can still use its memory.

**Try this first when building:** a small throwaway `.app`, built like a release, that asks for the permission and
records. If macOS does not ask, or stops the program, stop and revisit this spec.

## Acceptance criteria

- AC1: Given a Mac `config.json` from before this change, when SimCaddie starts, then the default microphone is opened
  without the web page. (test: TestOldSettingsUseNativeMic)
- AC2: Given a list of microphones, when one is looked up by name, then that one is used, an empty name gives the
  default, and a missing one gives "... is unplugged". (test: TestFindMic)
- AC3: Given each answer to the permission, then not answered and refused give their own message, and allowed gives
  none. (test: TestMicPermission)
- AC4: Given a microphone that failed, when it works again, then listening resumes and the message goes away.
  (test: TestNativeMic, exists)
- AC5: Given the default microphone is in use, when macOS' default changes, then the new one is opened. A microphone
  chosen by name stays. (test: TestDefaultMicChanges)
- AC6: Given audio is arriving, when recording stops, then `Record` returns, and nothing is passed on afterwards, also
  with the race detector on. (test: TestStopWhileRecording)
- AC7: Given the app does not keep up, when more audio arrives, then the callback does not wait for it.
  (test: TestSlowListener)
- AC8: Given the Mac's own microphone is chosen, when the web page sends audio, then it is refused.
  (test: TestBrowserAudio, exists)
- AC9: Given a microphone is opened, then the Mac is kept awake, and no longer once it is closed or fails to open.
  (test: TestKeepsMacAwake)
- AC10: Given SimCaddie runs from its `.app`, when the permission is refused, then the message names SimCaddie, and
  otherwise the app it was started from. (test: TestMicPermission)
- AC11: Given the snapshot build, then both Mac binaries build with `CGO_ENABLED=0`. (check: `make build-snapshot`)

The tests for AC2, AC3 and AC5 to AC7, AC9 and AC10 must not open a real microphone. Those in `_darwin_test.go` files only run on a
Mac, and CI has none, so they have to be run locally.

The README's "Differences between Windows and Mac" table and the first-start steps change with this.

## Garage check

On the Mac, with the release binary:

- Open SimCaddie from Finder for the first time. macOS asks for the microphone for SimCaddie, and after allowing it the bars move.
- Close the web page, say "hey, use driver" from where you stand, and check that the club changes.
- Refuse the permission (`tccutil reset Microphone <bundle ID>` asks again). The status says what to do, and
  allowing it in System Settings works. Note whether SimCaddie has to be restarted.
- Unplug and replug a chosen USB microphone, and change the default input in macOS while listening.
- Close the lid or let the Mac sleep, wake it, and check that it hears you again.
- Leave it listening for a full round. Check the CPU use, and that the Mac stays awake. After quitting,
  `pmset -g assertions` no longer lists SimCaddie.
- With Bluetooth headphones as the default microphone, check whether other sound gets worse.
- If you can, try both an Apple silicon and an Intel Mac.

## Decisions

1. The Mac's own microphone is the default after upgrading, as on Windows.
2. People open SimCaddie from Finder, so messages name SimCaddie. This is why the `.app` comes first.
3. The Mac is kept awake while SimCaddie listens, because sleeping in the middle of a round is worse. The README says so.

## Open questions

None here. How to quit, and signing, belong to the spec for the `.app`.
