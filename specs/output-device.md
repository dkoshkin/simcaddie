<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# Output device

## Goal

The player chooses in Settings which output device plays SimCaddie's sounds, right under the microphone. A sim PC
often sends sound to a projector or a TV, while the player wants to hear SimCaddie somewhere else.

"Save the last 15 seconds" is removed, together with the audio kept for it. Settings can then simply say "Audio is
never saved, and never leaves this PC."

## Non-goals

- A volume setting. Windows and macOS have one.
- New sounds, or new moments to play one.
- Moving Pureplay's own sound to another device.
- Playing sounds through the web page, also when its microphone is used.
- Choosing a device on Linux, which plays no sounds and is only for development.
- Another way to find out why something was not heard. The log still has the text of what was heard after the wake
  word.

## What you say

Nothing new. No phrases are added.

## Behavior

### Settings page

The Sounds section moves directly under Microphone. From top to bottom it has:

1. A dropdown labeled "Output device": "Default output device", then each device by name.
2. A "Test sound" button next to it.
3. The checkbox "Play a short sound when a command is understood, and a lower one when it is not", as now.

On a system that cannot choose a device, only the checkbox shows.

The list is read again when Settings opens, when the browser reports that a device was plugged in or removed, and
after "Test sound". A chosen device that is not in the list stays in the dropdown, and the section says "Headset is
unplugged. No sounds play until it is back, or you choose another one."

SimCaddie looks every 3 seconds whether the chosen device is there, so the message comes and goes by itself.

In the Microphone section, the line with "Save the last 15 seconds" becomes: "Audio is never saved, and never leaves
this PC."

### Status page

While the chosen device is unplugged and "Sounds" is on, the page shows the alert "Sounds: Headset is unplugged." with
a link to Settings. Anything that stops commands from working is shown instead of it, because only one alert shows at
a time. The tray icon does not change, because commands still work.

### Playing sounds

| Case | What happens |
| --- | --- |
| Default output device | The next sound uses whatever is the default in Windows or macOS by then, as now |
| A device is chosen | Every sound uses that one, also when the default changes |
| Another one is chosen | The next sound uses it, without a restart |
| The chosen one is unplugged | No sound, and no switch to another device. It is logged, and commands work as before |
| It is plugged in again | The next sound uses it, without a restart |
| It is unplugged during a sound | That sound is lost. The next one is tried again |
| Two devices have the same name | The first one is used, as with microphones |
| Another sound while one is playing | The new one replaces it, as now |
| "Sounds" is off | No sound for commands. The device can still be chosen and tested |

Which sound plays when does not change. The ball moving, another player's turn, a disconnect, read only and a refusal
all work as they do now.

### Test sound

- It plays the high sound on the saved device, also when Pureplay is not connected, or "Sounds" is off.
- If the chosen device is unplugged, "Headset is unplugged." shows below the button.
- It is not a command: nothing is added to the history, and nothing is sent to Pureplay.

### Audio is not kept

- SimCaddie no longer keeps the last 15 seconds in memory. Audio is dropped once the speech engine has used it.
- `/api/recording.wav` is gone and answers 404.
- The level bars, the silence warning and recognition do not change.

## Pureplay

Not used.

## Settings

- New field `speaker` in `config.json`: the name of the device. Empty is the default output device, and is left out of
  the file.
- An existing `config.json` has no `speaker`, so sounds keep playing on the default device. `sounds` keeps its value.
- An older version ignores the field, and drops it when it saves.

## How

- Windows plays sounds with `PlaySoundW`, which only knows the default device. It changes to `waveOut` in `winmm.dll`,
  the counterpart of the `waveIn` that the microphone uses. `WAVE_MAPPER` is the default device. There is no new
  dependency.
- `waveOut` cuts names off after 31 characters, as `waveIn` does for microphones.
- Memory given to `waveOut` stays pinned until Windows is done with it: reset, unprepare, then close.
- On a Mac, the device is set on the audio queue by its uid, as for the microphone. Core Audio lists the devices with
  output streams, without the hidden ones.
- `PlaySoundW` returns right away, but opening a `waveOut` device can be slow, and sounds are played while the app's
  lock is held. Windows therefore uses the Mac's `player`, which plays in its own goroutine and keeps only the newest
  sound. It moves out of `tone_darwin.go` into `speaker.go`, which both share, and so do its tests, so that CI runs them.
- The device is looked up by name for each sound, in that goroutine, and closed after it.
- `Options.Tone` also gets the name of the device. A new option lists the devices, and is nil on Linux.
- `GET /api/speakers` gives the names and whether choosing is supported. `POST /api/speakers/test` plays the test
  sound. Both ask the system without holding the lock, like `/api/startup`. Choosing one is a `speaker` action, like
  `mic`.
- `App.audio`, `recordSeconds` and `getRecording` are removed. `EncodeWAV` stays, because the sounds are made with it.
- `TestHearKeepsTheLastSeconds` goes. What it checks besides the recording moves to `TestHear`: audio is passed on,
  and a bad sample rate is refused. `TestBrowserAudio` checks the samples passed to the speech engine instead.

These change with it:

- README: "Audio is never saved, and never leaves your PC", and choosing the output device.
- `CLAUDE.md`: the rule becomes "Audio is never saved, and never leaves the PC", and the project map.
- `specs/mac-sounds.md`, `mac-microphone.md` and `start-with-windows.md`, where they mention choosing a speaker or the
  last 15 seconds.

- A goroutine checks the chosen device, without holding the lock, and only while one is chosen. `State` gets `speaker`
  and `speakerProblem`, which both pages use.

## Acceptance criteria

- AC1: Given a device is chosen on the page, when a command works or fails, then its sound is played on that device,
  also after a restart. (test: TestChooseSpeaker)
- AC2: Given a `config.json` without `speaker`, then the default device is used, and saving does not change the file.
  (tests: TestOldSettings, TestChooseSpeaker)
- AC3: Given a list of devices, when one is looked up by name, then that one is used, an empty name gives the default,
  and a missing one gives "Headset is unplugged". (test: TestFindSpeaker)
- AC4: Given the chosen device is unplugged, when a sound is played, then nothing is played on another device and it
  is logged. Once it is back, the next sound is played. (test: TestUnpluggedSpeaker)
- AC5: Given a device that is slow to open, when a sound is played, then the app does not wait for it. A newer sound
  replaces an older one, and the device is closed after each. (tests: TestSlowSpeaker, TestNewToneReplaces,
  TestSpeakerCloses, now on every system)
- AC6: Given Pureplay is not connected and "Sounds" is off, when "Test sound" is clicked, then the high sound is
  played on the chosen device and the history stays empty. An unplugged one gives an error to show. (test:
  TestTestSound)
- AC7: Given the page asks for the output devices, then it gets their names, or that choosing is not supported. (test:
  TestSpeakers)
- AC8: Given listing devices or the test sound is slow, then the app still handles commands meanwhile. (tests: TestSlowSpeakerList,
  TestTestSound)
- AC9: Given audio was heard, when `/api/recording.wav` is requested, then the answer is 404. (test: TestNoRecording)
- AC10: Given audio from a microphone, then all of it still reaches the speech engine, and a bad sample rate is
  refused. (tests: TestHear, TestBrowserAudio)
- AC11: Given the page, then it says "Audio is never saved, and never leaves this PC." and has no link to a recording.
  (test: TestNoRecording)
- AC12: Given a real Mac, when silence is played on the default device chosen by name, then macOS accepts it. (test:
  TestMacSpeaker, which is skipped without a speaker, and which CI does not run)
  On every system, asking for the real devices and playing silence do no harm. (test: TestSystemSpeaker)
- AC13: Given the chosen device is unplugged, then the page's state says so within seconds, and no longer once it is
  back or another one is chosen. (tests: TestSpeakerProblem,
  TestRunStartsEverything)
- AC14: Given the snapshot build, then the Windows and Mac apps build with `CGO_ENABLED=0`. (check: `make
  build-snapshot`)

The layout of the page, its alert and its unplugged message have no Go test. Check them in a browser with `make
run-dev`.

## Garage check

On the sim PC, with the release build:

- Upgrade without changing anything. Both sounds still play on the default device, as loud and as quickly as before.
- Choose each output device and click "Test sound". It comes from the right one, and Pureplay's own sound does not
  move.
- Say a command that works and one that SimCaddie does not know. Both sounds come from the chosen device, whole and
  without clicks.
- Unplug the chosen device. The Status page and Settings say so, nothing plays, and commands still work. Plug it in
  again, and the next sound plays.
- Unplug it during a sound. The next command still works, and its sound plays once the device is back.
- With the default chosen, change the default in Windows. The next sound follows it.
- Say "hey, use driver" right after a sound, several times. It is understood as well as before.
- Restart, and check that the choice is kept.

On a Mac, do the same with Bluetooth headphones as the chosen device.

## Decisions

1. The device can be chosen, and not only shown.
2. An unplugged device means silence, and not the default device, as with a chosen microphone.
3. The device, the test and the checkbox are in one Sounds section under Microphone.
4. The audio kept in memory goes too, and not only the link, so that "never saved" is plainly true.
5. The Status page also says that the chosen device is unplugged, because otherwise the sounds would just stop.
6. "Test sound" also works while "Sounds" is off, because the click asks for a sound.

## Open questions

None.
