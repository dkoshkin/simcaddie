<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# Mac app

## Goal

On a Mac, SimCaddie is a `SimCaddie.app` that is opened from Finder and quit from an icon in the menu bar. No Terminal
is needed. The [Mac microphone](mac-microphone.md) needs this, because macOS gives permissions to an app.

## Non-goals

- The built-in microphone, sounds, start at login and key presses.
- An Apple Developer ID, notarizing, the App Store, a `.dmg` or updating by itself.
- One download for both kinds of Mac. There is still one zip for Apple silicon and one for Intel.
- An icon in the Dock, or a window. The web page stays the only one.
- Any change to what the icon does on Windows. Only its code is shared with the Mac now.

## What you say

Nothing new. No phrases are added.

## Behavior

| Case | What happens |
| --- | --- |
| Opened from Finder | The icon appears in the menu bar and the web page opens. No Terminal window and no Dock icon |
| Opened again while running | The web page opens again. There is no second SimCaddie |
| Icon clicked | The status page opens, as on Windows |
| Icon right-clicked, or clicked with Control held down | The menu opens |
| "Quit" chosen | SimCaddie stops: the icon goes away, Pureplay is disconnected and the web page says it is offline |
| Web page closed | SimCaddie keeps running, as on Windows |
| Logging out or shutting down | SimCaddie stops and does not hold it up |
| Run from Terminal, such as in development | It works as today, with the icon as well. Ctrl+C still quits |
| `-background` | The web page does not open. The icon does appear |
| The menu bar cannot be used, such as over SSH | It is logged, and SimCaddie runs without the icon |

The menu is the same as on Windows, from the same code. Only Windows adds "Start with Windows", after Pause:

- The status in gray, such as "Waiting for Pureplay"
- Open status
- Commands
- Pause, with a check mark while paused
- Quit

The icon shows the same three states as on Windows (good, idle, problem) and the same tooltip. It has to be readable on
a light and a dark menu bar.

### First start

The download is not from a paid Apple developer, so macOS blocks it the first time. The README says to try to open it
once, and then choose "Open Anyway" in System Settings > Privacy & Security.

After an update, macOS sees a different app. It has to be allowed again, and macOS may also ask again for permissions
such as the microphone.

## Pureplay

No new commands or events.

## Settings

No new fields. Settings, log and speech engine stay in the same folders, so someone who ran the bare program keeps
everything.

## How

### The bundle

- `SimCaddie.app/Contents` has `MacOS/simcaddie`, `Info.plist` and an app icon in `Resources`. The program is the same
  single file, with everything embedded.
- `Info.plist` has the bundle ID `com.dimitrikoshkin.simcaddie`, the version, the oldest macOS that our
  Go version supports, and:
  - `LSUIElement`, so there is no Dock icon.
  - `NSMicrophoneUsageDescription`, for the microphone spec.
  - `NSLocalNetworkUsageDescription`, for Pureplay on another computer.
- The whole bundle gets an ad-hoc signature, which is free. This is required. Checked with `codesign` on a bundle made
  from today's builds: the Apple silicon one fails with "code has no resources but signature indicates they must be
  present", and the Intel one is not signed at all. Both are valid after ad-hoc signing. Without it, macOS can call the
  app damaged and offer no way to open it.
- GoReleaser only makes app bundles in its paid version. The free one can build the program into
  `SimCaddie.app/Contents/MacOS/`, with a build hook that adds the rest and signs it.
- Releases are built on Linux, where Apple's `codesign` does not exist. `rcodesign` signs there, added with
  `devbox add rcodesign`.

### The menu bar icon

- `internal/desktop/tray_darwin.go` gets `RunTray`, calling AppKit through purego's `objc` package. purego is already a
  dependency. The build stays `CGO_ENABLED=0`.
- AppKit only works on the program's first thread, so the main goroutine is locked to it from the start. `RunTray` is
  already called from there.
- Opening the app again does not start a second program: macOS tells the running one, which then opens the page.
- macOS slows down an app without a window (App Nap), and commands would be heard late. So SimCaddie tells macOS that it
  is busy while it runs. The Mac can still go to sleep.
- Menu choices do not run slow work on that thread, or the menu bar icon freezes.
- `iconPNG` and its colors move out of `icon_windows.go`, to be used by both.

**Try this first when building:** make the signed zip on Linux, download it through a browser on a Mac so that it is
quarantined, and open it. If macOS says it is damaged or gives no "Open Anyway", stop and revisit this spec.

### Rule changes

In `CLAUDE.md`, "each stay a single file" becomes: the Windows build stays a single file, and the Mac one a single
`.app` with everything inside. The user agreed to this. The project map and the README change with it.

## Acceptance criteria

- AC1: Given each status, then the menu has the lines above in that order, with the status first and the check mark
  only while paused. (test: TestMenu)
- AC2: Given the menu, when a line is chosen, then it opens the right page, pauses or goes on, or quits.
  (test: TestMenuChoices)
- AC3: Given SimCaddie is running, when "Quit" is chosen, then the program ends by itself without an error.
  (test: TestTrayQuit)
- AC4: Given SimCaddie runs from Terminal, when Ctrl+C is pressed, then it still ends. (test: the e2e suite, on a Mac)
- AC5: Given SimCaddie is running, when the app is opened again, then the page is opened. (test: TestReopen)
- AC6: Given the three icon states, then each gives a different image that can be decoded. (test: TestIcon)
- AC7: Given `make release-snapshot`, then each Mac zip has a `SimCaddie.app` with the version in its `Info.plist`, the
  program can be executed, and `codesign --verify --strict` accepts it. (check: on a Mac)
- AC8: Given the icon, when it is clicked, then the status page opens, and when it is right-clicked or clicked with
  Control held down, then the menu opens. (tests: TestLeftClick, TestRightClick)
- AC9: Given the change, then the Windows build and its tests are as before. (check: CI)

The menu lines and choices are plain Go, tested on every system. The tests in `_darwin_test.go` files only run on a
Mac, and CI has none, so they have to be run locally.

## Garage check

On a Mac, with a zip downloaded through a browser:

- Follow the README's steps for the first start, exactly as written.
- Check that the icon is readable on a light and a dark menu bar, and that it changes when Pureplay connects.
- Click the icon, right-click it, and click it with Control held down.
- On the sim PC, do the same with the icon next to the clock, and choose each menu line there too.
- Choose each menu line. After "Quit", Activity Monitor no longer lists SimCaddie.
- Close the page, open SimCaddie from Finder again, and check that the page comes back.
- Log out while it runs, and check that nothing holds it up.
- Set Pureplay's address to the sim PC. macOS asks about the local network for SimCaddie, and clubs work after that.
- Install a newer build over the old one, and note what macOS asks again.
- If you can, try both an Apple silicon and an Intel Mac.

## Decisions

1. A `.app` is fine, although it is really a folder.
2. "Quit" in the menu bar icon stops SimCaddie.
3. No paid Apple Developer ID for now. It can be added later without changing the app.
4. `rcodesign` is added to `devbox.json`. It is only used when building, and not part of the app.
5. The bundle ID is `com.dimitrikoshkin.simcaddie`: the domain simcaddie.dimitrikoshkin.com, written backwards as Apple
   does. Changing it later makes macOS forget the permissions.

## Open questions

None.
