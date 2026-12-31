<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# Updates

## Goal

Simcaddie says when a newer version is out, on Windows and Mac. On Windows, one click installs it and starts it again.

It is built in two steps, each its own pull request:

1. The notice, with a link to the release.
2. The "Update and restart" button on Windows.

## Non-goals

- Updating without a click. [auto-update.md](auto-update.md) added this later, on Windows. A bad release would reach
  everyone, and a restart could interrupt a round.
- Updating the Mac app from inside it. The whole `.app` would have to be replaced, and macOS may ask for the microphone
  again. The Mac gets the link.
- Signing the program or the releases. See "What this trusts" below.
- Choosing a version, going back to an older one, or prereleases.
- A "Check now" button.
- Updating the README and licenses, for someone who used the zip. Only the program is replaced.

## What you say

Nothing new. No phrases are added, so an update can never start by voice.

## Behavior

### Checking (step 1)

- Simcaddie asks GitHub for the latest release when it starts, and then every 24 hours while it runs.
- After a check that failed, it tries again in an hour. When it starts with Windows, the network may not be ready yet.
- The check runs in the background. It never delays starting, listening or a command.
- A failed check is only logged. The player sees nothing, because being offline is not a problem for simcaddie.
- The request holds nothing about the player, their settings or the game. GitHub sees the computer's IP address, as
  with any website.
- A version is offered only when it is newer than the running one, and the release has a file for this system. Until
  GoReleaser has added the files, a new release is not offered.
- Versions are compared as numbers, so 0.10.0 is newer than 0.9.0.
- Development builds (`dev-` and the commit, or `0.3.0-dev-` and the commit) never check.
- Settings has a "Check for updates" checkbox. It is on by default. Turning it off hides the notice and stops the
  requests. Turning it on checks right away.

### What it shows (step 1)

- A quiet bar at the top of the page says "Version 0.2.0 is available" and leads to Settings, where a card has the
  release notes. See [update-notice.md](update-notice.md), which replaced a line on the Status page.
  It is not an alert, no sound plays, and the tray icon does not change.
- The menu of the icon has the line "Version 0.2.0 is available", which opens Settings at "Updates". With `-background`
  the page does not open, so this may be the only place the player sees it.
- Settings gets an "Updates" section with the running version, the checkbox, and the card with a link to the release.

### Update and restart (step 2, Windows only)

The button is in the card in the "Updates" section, when a newer version is available.

| Case | Button |
| --- | --- |
| No round, or Pureplay is not connected | Works |
| A round is being played | Disabled, with "Finish the round first" |
| A round starts during the download | It finishes, then says "Ready. Finish the round first". It needs another click |
| Already updating | Shows the progress. Another click does nothing |

What a click does:

1. It downloads the `.exe` of the release, next to the running program under a temporary name. The page shows the
   progress as a percentage.
2. It checks the file's size and SHA-256 against what GitHub lists for that release.
3. It runs the new program with `-version`. This must print the expected version within 10 seconds. It catches a
   program that Windows or an antivirus blocks, before anything is replaced.
4. It renames the running program to a backup name, and gives the new one the original name. The path is unchanged, so
   "Start with Windows" and shortcuts keep working, also when the player renamed the file.
5. Simcaddie closes as it does with Quit. Once the address of the web page is free, it starts the new program with the
   same options as before, plus `-background`, so no second page opens.
6. The open page connects again by itself, and reloads when it sees another version. Settings then shows the new one.
7. The new program deletes the backup once its web page is up and speech recognition is ready. If it crashes before
   that, the backup stays, and the player can go back by renaming it. If deleting fails, it tries again at the next
   start.

The settings, the Pureplay approval and the microphone choice are kept, because they are in another folder.

### When it goes wrong (step 2)

The version that was running still works, and the page shows the reason and the link. The one exception is a new version
that crashes when it starts: the player then has to go back by hand.

| Failure | Result |
| --- | --- |
| No network, or the download stops | Temporary files are deleted. "The download did not finish." |
| Nothing arrives for 30 seconds | The same |
| Wrong size or SHA-256 | Deleted, and never run. "The download was damaged." |
| Opened from inside the zip, so it runs from the temporary folder | No download. "Unzip simcaddie to a folder first." |
| The new version crashes when it starts | The backup is still there. The README says how to go back |
| The folder cannot be written | "Simcaddie cannot write to its folder." |
| The new program does not start with `-version` | Deleted. "Windows did not let the new version start." |
| The new program cannot take the old one's name | The old one gets its name back |
| The new program cannot be started after closing | The old one gets its name back and is started. No reason is shown |
| Checking for updates is turned off during the download | Nothing is replaced |

The temporary name of `simcaddie.exe` is `simcaddie.downloading.exe`, and its backup is `simcaddie.before-update.exe`.

A file that is in use, such as by an antivirus, is tried again for two seconds. Quit waits until the program is replaced,
so that it never ends between the two renames, and simcaddie then does not start again.

Temporary files left over from a crash or a power cut are deleted at the next start, and the backup as in step 7. Only
the exact temporary and backup names are deleted, and only next to the program.

A power cut between the two renames in step 4 leaves the program under its backup name only. That is a very short time.
The player can rename it back, or download it again. The README says so.

### What this trusts

- Everything is fetched over HTTPS, and only from the releases of `dkoshkin/simcaddie`. A download link that points
  anywhere else is refused. GitHub's own redirect to its storage is followed.
- The SHA-256 catches a damaged file. It does not protect against someone who takes over the GitHub account, because
  they could change both. Downloading by hand has the same weakness today.
- The page can only ask for the update. It cannot choose the version or the address, so a request to the web page can
  never install something else.

## Pureplay

No commands. `session.matchActive` in the snapshot ("The state snapshot" and "Empty and transitional states" in
`protocol.md`) says whether a round is being played. Simcaddie already asks for a new snapshot on `match.started`,
`match.ended` and `context.invalidated`, so no subscription is added.

If Pureplay runs on another computer, the same applies.

## Settings

One new field in `config.json`:

| Field | Default | An existing file without it |
| --- | --- | --- |
| `checkUpdates` | `true` | Counts as `true` |

## How

- A new package `internal/update` asks for the latest release, compares versions, downloads, checks and replaces. It
  uses only the standard library. The address of GitHub is an option, so tests use a local server.
- The latest release comes from `https://api.github.com/repos/dkoshkin/simcaddie/releases/latest`. It leaves out drafts
  and prereleases, needs no token, and lists the size and `digest` of each file. A release without a digest is not
  offered.
- The file is found by the name that `.goreleaser.yaml` gives it: `simcaddie_windows_amd64.exe` for Windows, and
  `simcaddie_v<version>_darwin_<arch>.zip` for a Mac. The Windows release also has a zip with the licenses, which
  simcaddie does not use. A comment there says that the app depends on the names. They must not change, because versions
  that people already have would no longer find a newer one.
- The download has a size limit of 200 MB. The program is now 63 MB. It is not unpacked, because it is the program
  itself.
- `App` keeps the found version and the progress behind its lock. Requests, files and starting programs happen outside
  it. The click is an ordinary entry in `actions` that only wakes the background work, and checks for a round. The
  round is checked again right before the replacing.
- `app.Options` gets the updater as an interface, nil when there is none, so tests can use a fake one.
- `State` gets the running version, the offered version with its link, whether it can be installed here, the progress
  and any problem.
- Starting the new program is done in `cmd/simcaddie`, after `serve` has closed the web page and the log. The page's
  address and `log.txt` are then free, and the new program does not mistake the old one for a second copy.
- Renaming a running program works only on Windows, but the code for it is ordinary file renames, so the tests run on
  every system. Only Windows turns it on.
- The menu line is added in `menuLines`, so Windows and Mac both get it.
- This touches `state.go`, `actions.go`, `menu.go`, the Settings page and `main.go`, as `start-with-windows.md` does.
  That one is finished first.
- The README gets a section on updating, says that simcaddie contacts GitHub, and how to turn that off.

## Acceptance criteria

Step 1:

- AC1: Given a newer release with a file for this system, when simcaddie checks, then the page and the menu show its
  version, and the page links to it. (tests: TestUpdateNotice, TestMenu)
- AC2: Given the same or an older version, a release without a file or digest for this system, or an answer that makes
  no sense, then nothing is offered. (test: TestLatest)
- AC3: Given versions such as 0.9.0 and 0.10.0, then they are compared as numbers. (test: TestNewer)
- AC4: Given a development build, then no request is made. (test: TestNoCheckForDevBuilds)
- AC5: Given GitHub cannot be reached or refuses, then the page shows no problem, and the next attempt is an hour
  later. After an answer it is 24 hours later. (test: TestCheckAgain)
- AC6: Given a slow answer from GitHub, then commands and the page work meanwhile. (test: TestSlowCheck)
- AC7: Given the checkbox is turned off, then the notice goes away and no request is made, also after a restart. Turned
  on, it checks right away. (test: TestCheckUpdatesSetting)
- AC8: Given a `config.json` from before this change, then checking is on, and nothing else in it changes.
  (test: TestOldSettings)
- AC9: Given a check, then the request has no body, token or cookie, and nothing from the settings.
  (test: TestCheckIsAnonymous)

Step 2:

- AC10: Given an available update and no round, when the button is clicked, then the program at the original path is the
  new one, and simcaddie asks to be restarted. (tests: TestInstall, TestUpdateAction)
- AC11: Given a round is being played, then the button is disabled, and a request for the update is refused. After the
  round, or a disconnect, it works. (tests: TestNoUpdateDuringRound, TestRoundFromPureplay)
- AC12: Given a round starts during the download, then nothing is replaced until another click after the round.
  (test: TestRoundStartsDuringDownload)
- AC13: Given a download that stops, stalls, is too large, or has the wrong size or SHA-256, then the program is
  unchanged, the file is never run, nothing is left behind, and the page gives the reason. (test: TestBadDownload)
- AC14: Given a new program that fails, hangs or prints another version with `-version`, then the old one stays.
  (test: TestNewProgramDoesNotRun)
- AC15: Given a folder that cannot be written, or a failed second rename, then the old program is at its original path.
  (test: TestInstallFails)
- AC16: Given a release whose file is at another address than this project's releases, then it is refused.
  (test: TestLatest)
- AC17: Given two clicks, then there is one download. (test: TestUpdateAction)
- AC18: Given an update that was installed, when simcaddie closes, then the new program starts with the same options and
  `-background`, after the address is free. If it cannot start, the old one is put back and started.
  (test: TestRestart)
- AC19: Given a temporary file from before, when simcaddie starts, then it is deleted. A backup is deleted only once the
  page is up and speech is ready. No other file is deleted. (tests: TestCleanUp, TestSpeechStarts, TestBackupIsKept)
- AC20: Given a Mac, then the page is told that it cannot install, and shows only the link. (test: TestUpdateNotice)
- AC21: Given the built program and a local server with a newer release, when the update is installed on Windows, then
  the new version answers at the same address with the same settings. (e2e: "updates itself", Windows only)
- AC22: Given a program that runs from the temporary folder, then an update is refused with the reason, and nothing is
  downloaded. (test: TestUpdateFromTempFolder)

AC21 needs a way to point the built program at the local server. Two variables in `internal/update` hold the addresses,
and only the test build sets them, with `-ldflags`. They are never a flag or a setting, because that would let anyone who
can change it install any program.

## Garage check

Step 1, after a release newer than the installed one:

- The bar, Settings and the menu show the new version on the sim PC and the Mac. The link opens its release.
- Without internet, simcaddie starts and works as usual.

Step 2 can only be tried from a version that has the button to a newer one, so it takes two releases:

- Start from the `.exe` that was downloaded by itself, and update. It keeps its name, and the page shows the new
  version.
- Open `simcaddie.exe` from inside the zip without unzipping it. The button says to unzip it first.
- Update on the sim PC. Note whether Windows or the antivirus warns about it or blocks it.
- Afterwards the page shows the new version without being opened again, and "hey, use driver" works without a new
  approval in Pureplay.
- With "Start with Windows" on, restart the PC. The new version starts.
- During a round the button is disabled. After the round it works.
- Put `simcaddie.exe` in `C:\Program Files` and try to update. The page says that it cannot write there, and simcaddie
  keeps running.

## Decisions

1. A notice first, then the button. Each step is useful without the next.
2. Nothing is installed without a click. [auto-update.md](auto-update.md) changed this, and checks every hour.
3. The button is for Windows only.
4. The notice is quiet: no alert, sound or change of icon.
5. Simcaddie checks at every start, and not at most once a day. That needs no saved time, and a player who restarts it
   sees a new version sooner.
6. The SHA-256 comes from GitHub's answer instead of `checksums.txt`, which saves a download. Both are equally
   trustworthy.
7. The old program starts the new one after closing, instead of the new one waiting for the old.
8. Checking is on by default, with a checkbox to turn it off. The README says that simcaddie contacts GitHub.
9. Trusting GitHub is enough for now, so releases are not signed. Signing would protect players if the GitHub account
   is taken over, but only with a key kept outside GitHub, and each release would need a step by hand.
10. The update uses the `.exe` that is published by itself, and not the zip, so nothing has to be unpacked. Its name has
    no version, so it cannot show an old one after an update.

## Open questions

None.
