<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# Update banner and release notes

## Goal

A newer version is easy to notice, and Settings shows what is in it before the player installs it.

- A banner at the top of the page replaces the line above the details on the Status page. It leads to Settings.
- In Settings, one card replaces the two lines about versions. It has the update button, and the release notes in a
  part that opens.

This changes what [updates.md](updates.md) shows. How versions are found and installed stays the same.

## Non-goals

- Installing from the banner. The button stays in Settings, next to the release notes.
- Closing the banner. "Check for updates" turns it off, as before.
- Notes of the versions in between, for a player who skipped some. The link leads to GitHub, which has them all.
- Notes of the version that is running, such as after an automatic update.
- Other parts of the release notes: "Other Changes", new contributors and the full changelog.
- The menu of the icon. It stays as it is.

## What you say

Nothing new.

## Behavior

### The banner

- It says "Version 0.4.0 is available." with the link "Update in Settings". It is below the navigation, where the
  amber alert is, but in quiet colors, because nothing is wrong. No sound plays.
- The link opens Settings and scrolls to "Updates", which is the last section and would otherwise be out of sight.
- The old line on the Status page goes away.

| Case | Banner |
| --- | --- |
| Status, Commands or Distances, with a newer version | Shown |
| Settings | Hidden, because the card is there |
| An alert is showing | Hidden until the alert is gone. A problem matters more, and there is never more than one bar |
| A round is being played | Hidden until it ends, because the update cannot be installed before that |
| No newer version, or "Check for updates" is off | Hidden |

A Mac shows the same banner.

### The card in Settings

- The running version is next to the heading: "Updates", then "Version 0.3.0" in a softer color. It is there with or
  without a newer version. A development build shows "Development version" and its version, as now.
- With a newer version, a card below the heading says "Version 0.4.0 is available", with "Update and restart" as the
  main button.
- The rules of the button do not change, nor do its messages, such as "Downloading: 42%", "Finish the round first." or
  why it failed. They show in the card, below the button.
- On a Mac, the button is a link to the release, "Go to release page".
- Without a newer version there is no card.
- The checkboxes stay below it.
- The page does not name GitHub, in the card or its messages. The player only needs to know that it is the release page.

### The release notes

- The card has a part named "What's new", which is closed at first. It opens with a click or the keyboard.
- In it are "Breaking changes", "New features" and "Fixes", in this order, each with a list. Then comes the link "Go to
  release page". A Mac leaves out that link, because its button already leads there.
- A group without entries is left out. This is normal: 0.2.1 has only fixes, and 0.4.0 only features.
- Without any entries, "What's new" is left out, and the card has only the link. The update still works.
- It stays open while the page gets new state, such as the progress of the download.

An entry is made easier to read:

| On GitHub | In simcaddie |
| --- | --- |
| `* feat: install updates automatically on Windows by @... in https://...` | Install updates automatically on Windows |
| `* fix(web): show version by @dkoshkin in https://...` | Show version |
| `* Something without a type` | Something without a type |

### When the notes are missing or strange

The notes never decide whether a version is offered or installed.

| Notes | Result |
| --- | --- |
| Empty, missing or `null` | No "What's new" |
| None of the three headings, such as after they were renamed | The same |
| A heading without entries | That group is left out |
| HTML, links or Markdown in an entry | Shown as plain text, and never as part of the page |
| More than 20 entries in a group | The first 20. The link leads to the rest |
| Edited on GitHub later | The next check, within an hour, shows the new text |

## Pureplay

No commands or events. Whether a round is being played is already known.

## Settings

No new fields. An existing `config.json` does not change.

## How

- The answer from GitHub that simcaddie already asks for has the notes in `body`. There is no extra request, and nothing
  more is sent.
- `internal/update` reads them into three lists of text, `breaking`, `features` and `fixes`. They are in `Notes`, a part
  of `Release`, in a new file `notes.go`. It uses no Markdown library. The page only shows the lists, as text.
- The entries are the lines that start with `*` or `-` below a `###` heading that starts with
  "Breaking Changes", "Exciting New Features" or "Fixes", until the next heading. The emoji after those names are
  ignored.
- From an entry, it removes `feat:`, `fix:` and the same with a scope or `!`, any other type with a `!`, and
  the `by @... in https://...` at the end. Then it makes the first letter a capital.
- The headings come from `.github/release.yaml`. A comment there says that the app depends on them, because versions
  that people already have would no longer show the notes.
- `Release` can no longer be compared with `==`, so `TestLatest` and `TestUpdateNotice` need another way.
- The page only builds the notes again when the version or the notes changed. Otherwise they would close, or lose the
  focus, with every change of the microphone level.
- The banner links to `#/settings/updates`. It scrolls to "Updates" after the page has changed, because `hashchange`
  scrolls to the top.
- The README and `updates.md` say where the notice is now. `updates.md` no longer lists the release notes as a non-goal.

## Acceptance criteria

- AC1: Given the real notes of 0.3.0, when they are read, then there is one feature and there are two fixes, without the
  type, author and link, and nothing from "Other Changes". (test: TestNotes)
- AC2: Given notes with only features or only fixes, then the other lists are empty. (test: TestNotes)
- AC3: Given notes that are empty, missing, `null` or without the three headings, then all lists are empty and the
  version is still offered. (tests: TestNotes, TestLatestNotes)
- AC4: Given an entry with a scope, a `!`, no type, no author, or Windows line ends, then its text is kept and only the
  parts above are removed. (test: TestNotes)
- AC5: Given more than 20 entries in a group, then the first 20 are kept. (test: TestNotes)
- AC6: Given a newer version with notes, then the state for the page has all three lists. Without notes they are
  `[]`, not `null`. (tests: TestUpdateNotice, TestLatestNotes)
- AC7: Given `.github/release.yaml`, then it has the three headings that the app looks for. (test: TestNoteHeadings)
- AC8: Given notes with an entry below "Breaking Changes", then it is in that list and not in the others.
  (test: TestNotes)

## Garage check

In a browser, because there is no JavaScript test tool in this repo. A development build never checks for updates, so
use a build with a release version and a local server in place of GitHub, as `test/e2e/update_test.go` does:

- The banner shows on Status, Commands and Distances, and not on Settings, during a round or next to an alert.
- Its link ends at "Updates", also on a small screen.
- "What's new" opens with the mouse and the keyboard, and stays open during a download.
- With empty notes, the card has only the link.
- HTML in an entry shows as text.

On the sim PC, with the first release after the one that has this:

- The banner can be read from where you stand, and does not distract.
- "What's new" matches the release on GitHub, and "Update and restart" still works.

## Decisions

1. The running version is next to the heading, so that the card has one version in it. No other section has text there.
   The last line of the section was tried in the mock-ups instead, and not chosen.
2. The notes are closed at first, so that the button and the checkboxes stay in sight.
3. The headings are "Breaking changes", "New features" and "Fixes", shorter and without the emoji.
4. The notes are read in Go and not on the page, so that tests can check them.
5. The banner is hidden during a round, because the update cannot be installed then.
6. "Breaking changes" show too, and first, because they matter most before an update.
