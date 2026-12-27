<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# Mac sounds

## Goal

On a Mac, simcaddie plays the same two short sounds as on Windows: a high one when a command is understood, and a low
one when it is not, or when it fails. The web page can be closed while playing, so this is how to know without
looking at the screen.

## Non-goals

- New sounds, or new moments to play one, such as after only the wake word. Windows would need them too.
- A spoken answer.
- Choosing a volume in simcaddie. macOS has one. The [output device](output-device.md) can be chosen since.
- Sounds on Linux, which is only for development.
- Any change to what Windows plays, or when. It only starts to log a sound that could not be played.
- Making up for speakers that are slow to wake up, such as Bluetooth or HDMI ones. They may cut off the start of a sound.

## What you say

Nothing new. No phrases are added.

## Behavior

Windows and Mac behave the same in every case below. The app already decides when to play which sound, in code that both
share. Only the playing is missing on a Mac.

| Case | What happens |
| --- | --- |
| A command is understood, also a club that waits for the next shot | The high sound |
| Not understood after the wake word, or it cannot be done now | The low sound |
| Pureplay refuses it, or does not answer an aim change | The high sound first, and the low one once that is known |
| A club that is still waiting is dropped, as described below | No second sound. The Status page says why |
| A key command | The high sound once the key is pressed, or the low one if it cannot be, as always on a Mac |
| Talking without the wake word, or only the wake word | No sound |
| Anything said while paused | No sound, except for "wake up" |
| "Sounds" turned off in Settings | No sound |
| Another sound while one is playing | The new one replaces it, as on Windows |
| Another default speaker is chosen in macOS or Windows | The next sound uses the new one |
| The computer is muted | No sound. Commands work as before |
| It cannot be played, such as without a speaker | It is logged, and commands work as before |

A waiting club is dropped when Pureplay disconnects, when no shot is ready within a minute, when the shot is hit first,
or when the player chooses something else.

Sounds follow the Mac's normal volume, and not its alert volume. macOS asks for no permission.

Simcaddie's own microphone hears these sounds too, as on Windows. They must not be taken for a command, or spoil the
next one.

## Pureplay

Not used.

## Settings

No new fields. Windows and Mac use the same setting, from start to end:

- `sounds` in `config.json`, on by default.
- The same checkbox on the Settings page, with the same words. A change applies right away and is kept after a restart.
- The same check in the app, before anything is played. `PlayTone` itself does not know about the setting.

An existing `config.json` keeps its choice. For most players on a Mac that is on, so they start to hear sounds after
upgrading.

## How

- The two sounds, `PlayTone` and its log line move to `internal/audio/tone.go`, which Windows and Mac share. Each system
  only has a small part that plays the samples it is given. Since the [output device](output-device.md) can be chosen,
  Windows shares more of it, and that spec describes how.
- `internal/audio/coreaudio_darwin.go` has that part for the Mac. It plays with Audio Queue Services through purego, which
  the microphone already uses. There is no new dependency, and the build stays `CGO_ENABLED=0`.
- On Linux that part does nothing, and nothing is logged.
- `PlayTone` is called while the app's lock is held, and opening a speaker can be slow. Windows already returns right
  away. On a Mac the sound is handed to a goroutine of its own, which does the same. Only the newest sound is kept.
- The speaker is opened for each sound and closed after it. An open one would use power, and would not follow a change
  of speaker.
- Closing waits until macOS no longer uses the memory of the sound.
- macOS takes about 10 ms to say that a sound is running. It has only ended when it was running before.
- A club that is not in the bag played the low sound twice at once, on every system. It is played once now, which sounds
  the same.

## Acceptance criteria

- AC1: Given sounds are on, then a command that is understood plays the high sound, one that is not understood or cannot
  be done the low sound, and one that Pureplay refuses the high and then the low sound. Talk without the wake word plays
  none. (test: TestSounds)
- AC2: Given sounds are turned off on the page, when a command works or fails, then nothing is played, also after a
  restart. Once they are turned on again, the next command plays one. (test: TestSoundsSetting)
- AC3: Given the two sounds, then they differ, are 0.16 seconds long, and start and end quietly so that they do not
  click. Windows gets the same bytes as before. (test: TestTones. The bytes were compared once, while
  building)
- AC4: Given a command that is understood or not, then the shared `PlayTone` plays the high or the low sound, and logs it
  when that fails. (test: TestPlayTone, on every system)
- AC5: Given a speaker that is slow to open, when a sound is played, then `PlayTone` does not wait for it.
  (test: TestSlowSpeaker)
- AC6: Given a sound is playing, when another one is played, then the first one ends and the new one is played.
  (test: TestNewToneReplaces)
- AC7: Given a speaker that cannot be opened, when a sound is played, then it is logged, and the
  next sound is tried again. (test: TestBrokenSpeaker)
- AC8: Given a sound has ended, then the speaker is closed. (test: TestSpeakerCloses)
- AC9: Given a real Mac, when silence is played, then macOS accepts it without an error. (test: TestMacSpeaker, which
  is skipped without a speaker)
- AC10: Given the snapshot build, then both Mac apps build with `CGO_ENABLED=0`. (check: `make build-snapshot`)

The tests for AC5 to AC8 use a fake speaker. AC9 is in a `_darwin_test.go` file, which CI does not run, so it
has to be run on a Mac. The end-to-end tests play real sounds on a Mac, as they do on Windows.

The README's "Differences between Windows and Mac" table and the first lines of `CLAUDE.md` change with this.

## Garage check

On the Mac, with the release build and the web page closed:

- Say a command that works and one that simcaddie does not know. Both sounds can be told apart from where you stand.
- Say "hey, use driver" right after a sound, several times. It is understood as well as with sounds off.
- Change the speaker in macOS, and check that the next sound uses it.
- Play music while saying commands, and check that it goes on.
- Turn sounds off in Settings, and check that it is quiet. Restart, and check that it still is.
- On the sim PC, check that both sounds and the setting still work as before, and that they sound like those on the Mac.

## Decisions

1. Sounds are on after upgrading, as on Windows. They can be turned off in Settings.
2. No silence is played before a sound to wake up slow speakers. It would make every sound later.
3. Windows and Mac behave the same and use the same setting. What they can share, they share.

## Open questions

None.
