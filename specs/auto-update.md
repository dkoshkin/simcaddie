<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# Automatic updates

## Goal

On Windows, simcaddie installs a newer version by itself while nobody is using it. It is on by default, and a checkbox
in Settings turns it off.

A player who does not want to wait can install it with "Update and restart" in Settings, or from the menu of the icon.

This changes a decision in [updates.md](updates.md), which says that nothing is installed without a click. That spec
gives two reasons, and this one answers both:

- A bad release would reach everyone: a release is installed by itself only after it has been out for 3 days. Only a
  patch for the minor version that is running does not wait. A bad release can be taken back.
- A restart could interrupt a round: simcaddie restarts by itself only when it is quiet, as described below.

## Non-goals

- Updating the Mac app from inside it. It keeps the notice and the link.
- Going back to the old version automatically when the new one crashes. The backup and the steps in the README stay.
- Choosing the time, or the 3 days.
- Replacing a bad version on computers that already have it, other than with a newer release.
- Patches for older minor versions, such as 0.4.1 after 0.5.0 is out. Everyone should be on the latest version, so the
  fix is released as 0.5.1.
- A message or sound after an update. Settings shows the running version, and the log says what happened.
- Changing how a download is checked, or what is trusted.

## What you say

Nothing new. No phrases are added.

## Behavior

### When a release is old enough

- The 3 days count from when GitHub says the release was published, by the computer's clock.
- Only the latest release counts. For someone on 0.2.0, the 3 days start over when 0.3.1 comes out two days after 0.3.0.
- A release without a publishing time is never installed by itself, unless it is a patch that does not wait.
- The notice and the "Update and restart" button do not wait. They work as now, from the first check that finds it.

### Patches for the running version do not wait

A release is a patch for the running version when only the last number is higher:

| Running | Latest release | Installs by itself |
| --- | --- | --- |
| 0.3.0 | 0.3.1 | Right away |
| 0.2.0 | 0.3.1 | After 3 days, because it brings everything new in 0.3 |
| 0.3.1 | 0.4.0 or 1.0.0 | After 3 days |

- Such a patch skips the 3 days. Everything else stays the same: simcaddie has to be quiet, it tries each version once,
  and the download is checked.
- To notice it soon, simcaddie now looks for a newer version every hour instead of every 24 hours, and also right after
  Pureplay closes. So a computer that is not being used for golf has it within about an hour, and one that is has it
  right after playing.
- It never interrupts Pureplay.

### A bad release

A release is taken back by marking it as a pre-release on GitHub, on its page or with
`gh release edit v0.3.0 --prerelease`. GitHub then gives the release before it as the latest one, so:

- Simcaddie no longer offers or installs it. The notice, the button and the line in the menu go away at the next check.
- This also works for versions of simcaddie from before this change, and for the download button on the website.
- Simcaddie asks GitHub right before it installs by itself, so a release that was taken back is not installed.
- Whoever already has it keeps it until a newer release. Publish a fix as a patch of the same minor version, which does
  not wait for them.

### When simcaddie is quiet

All of these have to be true:

- Pureplay is not connected, and simcaddie is not waiting for approval or refused. Those two mean Pureplay is running.
- No microphone is in use: no test, and no audio from the web page's microphone.
- Simcaddie is not paused. A pause is not saved, so a restart would start listening again.
- Nothing answered the last attempt to connect to Pureplay. An attempt that Pureplay turns away does not count.
  Simcaddie tries again about a second after a connection ends, so this shows that Pureplay is really closed, and not
  that the connection was lost for a moment during a round.

- The connection to another computer was not lost during a round. A network that is down looks the same as closing
  Pureplay there. It then waits for the next connection, or until simcaddie starts again.

There is no other wait. It installs right after simcaddie starts, or right after Pureplay closes, also when the page is
open.

### What happens

Once a release is old enough and simcaddie is quiet:

1. It asks GitHub again. A release that was taken back or replaced since the last check is then not installed.
2. It downloads and checks the new version, exactly as the button does. An earlier download of the same version is used
   again.
3. It checks once more that it is still quiet. If not, nothing is replaced, and it starts again at step 1 the next time
   it is quiet.
4. It saves which version it is about to install, then replaces the program and restarts, as the button does. No page
   opens. An open page reconnects and reloads.

### One try for each version

Simcaddie never installs a version by itself that it already installed, also not after a click. If that version does not
work and the player puts the old one back, the old one must not install it again right away. The same goes for older
versions, which GitHub offers again when a release is taken back. The button still can, and the next release is
installed as usual.

### Cases

| Case | Result |
| --- | --- |
| Pureplay connects during the download | The download finishes. Nothing is replaced until it is quiet again |
| "Update and restart" is clicked during an automatic download | One download, and then the rules of the button apply |
| The checkbox is turned off during an automatic download | Nothing is replaced |
| GitHub cannot be reached in step 1 | Nothing is installed. It tries again after an hour |
| The download or the replacing fails | Settings shows why. It tries again after 24 hours, or an hour for such a patch |
| The version to install cannot be saved | Nothing is replaced without a click, or it could repeat forever |
| The new version cannot be started | The old one is put back and started, as now. It does not try that version again |
| The new version crashes later | The player puts the backup back by hand, as now. It is not installed again |
| Development build | Never checks, so never updates |

### What it shows

- Settings gets the checkbox "Install updates automatically", under "Check for updates". It shows only on Windows.
- While "Check for updates" is off, it is disabled, and nothing is installed.
- Below it: "When Pureplay is closed, a few days after a release."
- An automatic download shows its progress in Settings, as a click does. The "Update and restart" button can still be
  clicked during it, unless a round is being played.
- The notice on the Status page stays as it is.

### The menu of the icon

Where simcaddie can install updates, the line "Version 0.3.0 is available" becomes one that installs it:

| Case | Line in the menu |
| --- | --- |
| An update is available | "Update to 0.3.0 and restart", with a yellow mark next to it |
| A round is being played | "Update to 0.3.0 after the round", gray, and it cannot be chosen |
| The player already started the update | "Updating to 0.3.0", gray, and it cannot be chosen |

- Choosing it does the same as the button, by the same rules. It also opens Settings, which shows the progress and the
  reason if it fails.
- The mark is a small yellow picture in front of the text. Windows draws the rest of the menu in its own style, so the
  line itself is not yellow.
- The icon next to the clock does not change color. Orange there already means that something is wrong.
- On a Mac, the line stays as it is, without a mark, and opens Settings at "Updates".

## Pureplay

No commands or events are used. Only the state of the connection matters.

## Settings

Two new fields in `config.json`:

| Field | Default | An existing file without it |
| --- | --- | --- |
| `autoUpdate` | `true` | Counts as `true`, so existing players get automatic updates too |
| `triedUpdate` | none | The last version that simcaddie installed, or was about to |

An existing file with `checkUpdates` set to `false` keeps that, so nothing is checked or installed.

## How

- `Release` gets the publishing time, from `published_at` in the answer that `internal/update` already reads. Whether it
  is a patch for the running version follows from comparing the two.
- `checkEvery` becomes an hour. GitHub allows 60 requests an hour from one address, so that is far below its limit. The
  check after Pureplay closes also counts as one, and the next one is an hour later.
- A bad release needs no code, because `releases/latest` leaves out pre-releases. Try it once on GitHub before relying
  on it, also with release-please, which has to pick the right next version afterwards.
- The waiting is one more background function in `internal/app`, next to `runUpdates`. It uses the same `Updates` and
  `Installer`, and shares `installNewer` with the button. Only one install runs at a time.
- Asking, downloading and replacing stay outside the lock. The last check for quiet and saving `triedUpdate` happen
  together, with the lock held, right before the replacing.
- `Disconnected` is already called when a connection ends and after every failed attempt. It now also says whether
  nothing accepted the connection.
- `save` only records a failure for the page, so saving `triedUpdate` needs its result.
- If the replacing fails, `triedUpdate` goes back to what it was, because that version never ran.
- The menu gets what the line should say from the app, and starts the update through the same code as the page's action.
  A round that starts while the menu is open is still refused.
- `menuLine` says whether it has a mark. `tray_windows.go` draws it as a bitmap for the menu item, through `winapi`, and
  frees it with the menu. The Mac ignores it.
- Installing and restarting do not change: `internal/update/install.go` and `cmd/simcaddie/restart.go` stay as they are.
- The local server in the e2e tests gives no publishing time, so the "updates itself" test still tests only the button.
- `updates.md` gets a line at its non-goal and at decision 2 that points here.
- The README says that simcaddie asks GitHub once a day, which is now every hour. Its part on releases explains that a
  patch installs right away for players on the same minor version, and how to take a release back.
- The README says "It never does this by itself". That section now explains automatic updates and how to turn them off.
  The pull request says so clearly too, because it becomes the release note.

## Acceptance criteria

- AC1: Given a release that has been out for 3 days and a quiet app, then it is downloaded, replaced and restarted
  without a click. (test: TestAutoUpdate)
- AC2: Given a release that is newer than 3 days, then it is offered but not installed. It is installed once the 3 days
  are over, without waiting for the next check. (test: TestAutoUpdateWaitsForRelease)
- AC3: Given a release without a publishing time, or with one that makes no sense, then it is still offered, and never
  installed by itself. (tests: TestPublished, TestAutoUpdateWaitsForRelease)
- AC4: Given Pureplay is connected, waiting for approval or refused, or a microphone is in use, or simcaddie is paused,
  then nothing is installed. (test: TestAutoUpdateWaitsForQuiet)
- AC5: Given Pureplay closes, when nothing answers the next attempt to connect, then it installs right away. (test:
  TestAutoUpdateAfterDisconnect)
- AC6: Given a connection that ends, when the next attempt to connect works or Pureplay turns it away, then nothing is
  installed. (test: TestAutoUpdateAfterDisconnect)
- AC7: Given simcaddie just started, when the first attempt to connect to Pureplay fails, then it installs right away.
  It does not before that attempt has ended, or when Pureplay answers. (test: TestAutoUpdateAtStart)
- AC8: Given Pureplay connects during the download, then nothing is replaced. When it is quiet again, the same download
  is used. (test: TestConnectDuringAutoUpdate)
- AC9: Given a release that was taken back or replaced after the last check, then it is not installed. (test:
  TestAutoUpdateAsksAgain)
- AC10: Given a version that was installed by itself or with a click, when the old version runs again, then it is not
  installed again by itself, also after a restart. The button still works, and a newer release is installed. (tests:
  TestAutoUpdateOnce, TestClickedUpdateOnce, TestAutoUpdateNotBack)
- AC11: Given `triedUpdate` cannot be saved, then nothing is replaced by itself. (test: TestAutoUpdateCannotSave)
- AC12: Given a download or a replacing that fails, then the page shows the reason, and the next try is 24 hours later.
  For a patch that does not wait, or when GitHub cannot be asked, it is an hour later. (test: TestAutoUpdateFails)
- AC13: Given a click during an automatic download, then there is one download, and it is installed by the rules of the
  button. (test: TestClickDuringAutoUpdate)
- AC14: Given either checkbox is off, also when it is turned off during the download, then nothing is installed by
  itself. (test: TestAutoUpdateSetting)
- AC15: Given an app that cannot install updates, as on a Mac, then nothing is installed by itself, and the page is told
  to hide the checkbox. (test: TestAutoUpdateSetting)
- AC16: Given a `config.json` from before this change, then automatic updates are on, a `checkUpdates` of `false` is
  kept, and nothing else in it changes. (test: TestOldSettings)
- AC17: Given the player quits during an automatic update, then simcaddie never ends with the program halfway replaced.
  (tests: TestQuitDuringInstall, TestQuitDuringFailedInstall)
- AC18: Given an available update that can be installed, then the menu has a marked line to install it. During a round,
  or once the player started the update, it is gray. On a Mac it only opens Settings. (test: TestMenu)
- AC19: Given that line is chosen, then the update starts by the rules of the button, and Settings opens. If a round
  started meanwhile, nothing is installed. (tests: TestMenuChoices, TestUpdateFromMenu)
- AC20: Given a patch for the running version, when simcaddie is quiet, then it is installed without the 3 days. While
  Pureplay is connected it is not. (test: TestPatchUpdate)
- AC21: Given version 0.2.0 is running, when the latest release is 0.3.1, then it waits the 3 days. With 0.3.0 running
  it does not. (tests: TestIsPatch, TestPatchUpdate)
- AC22: Given simcaddie keeps running, then it checks every hour, and also right after Pureplay closes. (tests:
  TestCheckAgain, TestPatchUpdate)
- AC23: Given GitHub gives an older release as the latest one than before, then the newer one is no longer offered or
  installed. (tests: TestUpdateNotice, TestAutoUpdateAsksAgain)
- AC24: Given Pureplay on another computer, when the connection is lost during a round, then nothing is installed until
  it has connected again. (test: TestAutoUpdateFromAnotherComputer)

## Garage check

This needs a version that has automatic updates, and a newer release that has been out for 3 days. On the sim PC:

- Start simcaddie without Pureplay. It soon restarts by itself, no second page opens, and Settings shows the new
  version. Note whether Windows or the antivirus warns about it.
- Start simcaddie while Pureplay is open, and play. Nothing restarts. Close Pureplay, and it updates right away.
- After an automatic update, "hey, use driver" works without a new approval in Pureplay, and "Start with Windows" still
  starts simcaddie.
- Put the old version back as the README describes. It does not update to that version again, and the button still
  works.
- Turn the checkbox off. Nothing is installed, and the notice still shows.
- With an update available, the menu of the icon has the yellow mark, also in dark mode and with a scaled display.
  Choose the line. Settings opens, and simcaddie updates.
- Publish a patch for the installed version. It is installed within about an hour without Pureplay, or right after
  closing it.
- Mark a new release as a pre-release. The notice goes away within an hour, and the website downloads the one before it.

In a browser, because there is no JavaScript test tool in this repo:

- The checkbox is disabled while "Check for updates" is off, and hidden on a Mac.

## Decisions

1. On by default for everyone, also for players who already have simcaddie.
2. It restarts by itself only while Pureplay is not connected, which is stricter than the button.
3. A release has to be out for 3 days. There is no automatic way back to the old version.
4. Windows only. The Mac is left for later.
5. It updates right after starting or after Pureplay closes, once an attempt to connect has failed. There is no other
   wait.
6. The menu of the icon can install the update too. Only a mark is yellow, because a line in a color of its own would
   mean drawing the whole line ourselves, and it would no longer follow Windows' style.
7. The download also waits until simcaddie is quiet. That keeps about 63 MB off the network during a round.
8. For everything but such a patch, each new release starts the 3 days over. The button and the menu do not wait.
9. A patch skips the 3 days only for players who already have that minor version, so nobody gets new features early.
   Nothing has to be marked by hand. A bad patch still reaches those players within about an hour.
10. A bad release is marked with GitHub's own pre-release setting instead of a marker of ours. That also works for older
    versions and the website.
11. Simcaddie checks every hour, for everyone, so that a patch arrives soon.
12. Simcaddie only looks at the latest release, and older minor versions get no patches. That keeps everyone on one
    version, and needs no second branch.

## Open questions

None.
