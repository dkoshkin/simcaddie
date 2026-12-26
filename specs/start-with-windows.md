<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# Start with Windows, and listen only with Pureplay

## Goal

SimCaddie can start with Windows and be ready when Pureplay is, without the microphone being on all day. The PC's own
microphone is open only while SimCaddie is connected to Pureplay. "Start with Windows" moves from the tray menu to the
Settings page.

## Non-goals

- Starting SimCaddie at the moment Pureplay starts, or closing it when Pureplay closes. Something would have to watch
  for Pureplay anyway, so SimCaddie itself waits instead.
- Start at login on Mac.
- Loading the speech model only when Pureplay connects. It still loads at start and stays in memory.
- A setting to keep the microphone always on.
- Changing the web page's microphone. The player starts that one with a click.
- Showing whether "Start with Windows" was disabled in Task Manager. Windows keeps that somewhere else.

## What you say

Nothing new. No phrases are added.

## Behavior

"The microphone" below is the computer's own, on Windows and Mac.

### When the microphone is on

| Case | Microphone |
| --- | --- |
| Pureplay is not running, or its accessories are off | Closed |
| Waiting for approval in Pureplay, or refused | Closed |
| Connected, also read only | Open |
| Connected, between rounds or on another player's turn | Open |
| Paused with "go to sleep" or the Pause button, while connected | Open, because it has to hear "wake up" |
| Pureplay disconnects or closes | Closed right away |
| Pureplay address changed | Closed until the new address connects |
| Microphone test, see below | Open for up to 30 seconds |
| Web page's microphone chosen | Closed, as now |

- Closed means released, so Windows and macOS stop showing that the microphone is in use. On Mac, SimCaddie also stops
  keeping the computer awake.
- When it closes, the level goes to zero and any microphone problem is forgotten. The last 15 seconds can still be saved
  from Settings.
- Nothing heard through this microphone becomes a command unless Pureplay is connected, also when the audio was
  recorded just before a disconnect. It is not logged, and no sound plays.
- Clubs that wait for the next shot and commands without an answer fail on a disconnect, as now.
- On Mac, macOS asks to allow the microphone the first time it is opened. That is now at the first connection or test,
  not at the first start.

### What it shows

- While closed for this reason, the microphone's status is "Waiting for Pureplay". This is not a problem: the tray icon
  is the idle one, and the page shows no microphone alert.
- The Status page says that it is waiting, and does not suggest something to say, until there is a command to show.
- Approval and refusal messages stay as they are.

### Testing the microphone

- Settings gets a "Test microphone" button next to the microphone. It shows only when the computer's own microphone is
  chosen and Pureplay is not connected.
- It opens the microphone for 30 seconds, so the bars move. The button then says "Stop test", which ends it early.
- Speech is ignored during the test, as described above. The page says so.
- If Pureplay connects during the test, the test ends, the microphone stays open and commands work.
- Choosing another microphone during the test switches to it. The 30 seconds do not start over.
- A microphone problem during the test shows as it does now.
- The 30 seconds also end if the page is closed.

### Connecting sooner

- Today the wait between attempts to connect grows to 30 seconds, so the microphone could come on that late. When
  nothing answers at a loopback address, the wait now grows to 5 seconds at most.
- Everything else still waits up to 30 seconds: Pureplay on another computer, and a Pureplay that answered and then
  closed the connection. A refusal or a cooldown is respected as now.

### Key commands need the connection

Today "mulligan", views and the player's own keys work by voice without a connection, because they only need Pureplay's
window. With the microphone closed they no longer do. The player needs "Allow apps from" set in Pureplay, and SimCaddie
approved. The README already lists both as steps. Read-only access is enough.

Running a command from the Commands page, or through the web page's microphone, works as it does now.

### Start with Windows

- Settings gets a "Start with Windows" checkbox. It shows only on Windows, and the tray menu no longer has it.
- It is off until the player turns it on, as now. SimCaddie never turns it on by itself.
- It uses the same registry entry as now, so whoever turned it on before keeps it.
- The entry holds the full path of the program. When SimCaddie starts and the entry exists but is for another path, it
  is changed to the copy that is running. An update unzipped to another folder therefore works after opening it once.
- A copy that finds SimCaddie already running only opens the page, as now, and leaves the entry alone.
- If the entry cannot be updated, that is logged, and SimCaddie starts as usual.
- SimCaddie still starts with `-background`, so the web page does not open. The tray icon appears.
- The checkbox shows what the registry says each time Settings is opened, because the player can also change it there.
- If Windows refuses the change, the reason shows next to the checkbox, and the checkbox goes back.

## Pureplay

No new commands or events. From `protocol.md`:

- "Reconnecting" says to wait 1, 2, 4 and up to about 30 seconds, and not to hammer it. The 5 second limit applies only
  when nothing accepts the connection, so those attempts never reach Pureplay.
- The pairing cooldown and the close codes `4401`, `4403`, `4408` and `4429` keep their present handling.

## Settings

No new fields, and an existing `config.json` is unchanged. "Start with Windows" is only in the registry.

## How

- `runMic` opens the microphone only while it is wanted: connected, or testing. Everything that changes this wakes it
  through `micChanged`, and `record` stops when it is no longer wanted.
- `tick` ends the test.
- `heard` ignores speech from the computer's own microphone while not connected. This also covers audio still
  queued for the speech engine.
- The registry is changed by running `reg.exe`, which is slow. It is read directly, because `reg.exe` can garble a path
  with letters such as é. `actions` run with the lock held, so the checkbox gets its own web request,
  like `/api/mics`, which does not take the lock.
- When the microphone opens, closes or changes, or a test ends because Pureplay connected, the recognizer starts over.
  Half a sentence from before is then not joined to the next one. (test: TestHalfASentence)
- `app.Options` gets the startup setting as an interface, nil on other systems, so tests can use a fake one. The code
  in `startup_windows.go` stays there. Renaming the old SimVoice entry keeps working.
- Updating the path runs in the background after the web page's address is taken, so it does not slow down starting, and
  a second copy never gets that far.
- The README's setup steps, its table of differences, and the parts of `mac-app.md` and `mac-microphone.md` that this
  changes are updated too.

## Acceptance criteria

- AC1: Given Pureplay is not connected, when SimCaddie runs, then the microphone is never opened, and the status is
  "Waiting for Pureplay" without a problem in the tray. (tests: TestMicWaitsForPureplay, TestTrayStatus)
- AC2: Given SimCaddie waits for approval or was refused, then the microphone is closed. Once approved, also read only,
  it opens. (test: TestMicNeedsApproval)
- AC3: Given the microphone is open, when Pureplay disconnects or its address changes, then the microphone is released.
  It opens again after the next connection. (test: TestMicClosesWithPureplay)
- AC4: Given SimCaddie is paused while connected, then the microphone stays open and "wake up" works.
  (test: TestPausedKeepsMicOpen)
- AC5: Given Pureplay is not connected, when a command is recognized from the computer's own microphone, then nothing
  runs, no sound plays, and nothing is logged or added to the history. (test: TestNoCommandsWithoutPureplay)
- AC6: Given Pureplay is not connected, when the test starts, then the microphone opens and the level moves. It closes
  after 30 seconds, or when the test is stopped. (test: TestMicTest)
- AC7: Given a running test, when Pureplay connects, then the microphone stays open past the 30 seconds and commands
  work. (test: TestConnectDuringMicTest)
- AC8: Given a running test, when another microphone is chosen, then that one opens, and the test still ends on time.
  (test: TestChangeMicDuringTest)
- AC9: Given the web page's microphone is chosen, then it works as before, connected or not, and the computer's own
  stays closed. (tests: TestBrowserAudio, TestBrowserMicWithoutPureplay)
- AC10: Given nothing listens at a loopback address, then attempts are never more than 5 seconds apart. For another
  address, or after a connection that was made and closed, the wait still grows to 30.
  (tests: TestRetryWait, TestKeepsTryingHere)
- AC11: Given a refusal or a cooldown, then SimCaddie waits as it did before. (tests: TestRefused, TestRetryWait)
- AC12: Given Windows, when the checkbox is changed, then the startup entry is changed, and the page shows what the
  registry says. A failure gives its reason. (test: TestStartupSetting)
- AC13: Given a system without the startup setting, then the page is told to hide the checkbox.
  (test: TestStartupSetting)
- AC14: Given a slow registry, when it is read or changed, then the rest of the app does not wait for it.
  (test: TestSlowStartupSetting)
- AC15: Given the setting was never turned on, when SimCaddie starts, then no startup entry is made.
  (tests: TestStartupPath, TestRunRefreshesStartup)
- AC16: Given a startup entry for another path, when SimCaddie starts, then the entry is for the running copy, with
  `-background`. An entry that is already right is not written again.
  (tests: TestStartupPath, TestRunRefreshesStartup)
- AC17: Given the tray menu, then it has no "Start with Windows". (test: TestMenu)
- AC18: Given a `config.json` from before this change, when it is loaded and saved, then it is unchanged.
  (test: TestOldSettings)

## Garage check

On the sim PC:

- Before upgrading, turn on "Start with Windows" in the tray menu. After upgrading, the checkbox in Settings is on.
- Restart the PC. The tray icon appears, no page opens, and Windows does not show the microphone as in use.
- Start Pureplay. Note how long it takes until the microphone is on, then say "hey, use driver" and "hey, take a
  mulligan".
- Close Pureplay. Windows stops showing the microphone as in use. Start it again, and commands work again.
- Without Pureplay, use "Test microphone". The bars move, and the microphone goes off by itself.
- With the checkbox on, move `simcaddie.exe` to another folder, open it once and restart the PC. SimCaddie starts from
  the new folder.
- Turn the checkbox off and restart the PC. SimCaddie does not start.
- Check whether the first words are missed when talking right after the microphone comes on.

On the Mac:

- With the microphone permission reset, start SimCaddie. macOS asks only when Pureplay connects or the test starts.
- After Pureplay disconnects, the orange dot goes away and `pmset -g assertions` no longer lists SimCaddie.

## Decisions

1. SimCaddie starts with Windows and waits, instead of a separate watcher that starts it with Pureplay.
2. The microphone follows the connection for everyone, on Windows and Mac, without a setting.
3. Voice commands need the connection, also those that only press a key.
4. The test lasts 30 seconds, and commands are ignored unless Pureplay is connected.
5. The wait of 5 seconds is only for when nothing answers on the same computer, to follow Pureplay's advice otherwise.
6. "Start with Windows" is off by default.
7. The startup entry follows the copy that was opened last. Trying another copy, such as a development build, also takes
   it over, until the usual one is opened again.

## Open questions

None.
