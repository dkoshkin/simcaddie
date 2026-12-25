---
name: "simcaddie-spec"
description: "Spec, build and review SimCaddie features (Go voice control for Pureplay). Use for new commands, speech, Pureplay API, key press or settings changes in the simcaddie repo."
---

# SimCaddie: spec, build, review

`CLAUDE.md` has the project map, tooling, rules, checks and commit conventions. Read it first if it is
not already loaded. They apply to every stage here.

Pick the stage from the request:

- An idea or feature with no spec: **Spec**
- A path to a spec, or "build": **Build**
- "review": **Review**

Skip the spec for a small, obvious change (a typo, a label, one more phrase for an existing
command). Make the change, add a test, and run the checks.

## Spec

Do not write code in this stage.

1. Read the README, the code the feature touches, and its tests. The repo is the authority: if it
   disagrees with this skill or `CLAUDE.md`, follow the repo and say so.
2. If the feature needs Pureplay, confirm the command or event exists in the
   [Accessory API protocol](https://github.com/PureplayGolf/Pureplay-Accessory/blob/main/docs/protocol.md).
   Never guess at an API. Check these sections:
   - "Sending commands": apps can only change aim and club. There is no command to play a shot, and
     `aim.set` is only for apps Pureplay has approved.
   - "Readiness": `allowedCommands` and `blockers` decide what can be sent now.
   - "Event reference": a new event must also be added to `subscriptions`.

   If the API cannot do it, say so and ask whether a keyboard shortcut is acceptable. Shortcuts come
   from Pureplay's "Keyboard shortcuts" help page.
3. Interview the user, a few questions at a time, only about what the code cannot answer. Cover
   whichever of these apply:
   - What exactly do they say, and what other wordings should work?
   - Could it be confused with an existing command or ordinary golf talk?
   - What happens while the ball is moving, on another player's turn, or between shots?
   - What if Pureplay is disconnected, read-only, or refuses the command?
   - What should the Status page show, and which sound plays?
   - Is a wrong trigger harmless, or does it cost a shot?
   - What is out of scope?
4. Write `docs/specs/<feature>.md` using the template, show the user the open questions, and stop.
   Tell them to edit it, commit it, and start a fresh session to build.

### Template

```markdown
<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# <Feature>

## Goal

## Non-goals

## What you say

| Phrase | Result | Near misses that must not trigger it |
| --- | --- | --- |

## Behavior

Normal case, ball moving, other player's turn, disconnected, read-only, refused.

## Pureplay

API command or event used (with its section in protocol.md), or the key pressed.

## Settings

New fields, defaults, and what an existing config.json does.

## Acceptance criteria

- AC1: Given ..., when ..., then ... (test: TestName)

## Garage check

What can only be confirmed with the real mic, room and Pureplay.

## Open questions
```

Each criterion must be provable by a named Go test, or be listed under Garage check.

## Build

1. Read the spec. If it is wrong or ambiguous, stop and ask. Do not work around it.
2. If on `main`, create a branch. Pre-commit rejects commits to `main`.
3. Write a failing test for each criterion first. Use the existing fake Pureplay server and
   test helpers rather than new mocks. Run one with `devbox run -- make test GOTEST_RUN=TestName`.
4. Implement the smallest change that passes. No unrelated cleanup.
5. Run the checks in `CLAUDE.md` and show their output.
6. If behavior ended up different, update the spec in the same change. Update the README's
   command table when what you can say has changed.
7. Go on to Review.

## Review

Use a subagent that has not seen the build conversation. Give it the spec path and this prompt:

> Review this branch's changes since `main`, including uncommitted and untracked files, against the
> spec and the "Rules every change keeps" section of `CLAUDE.md`. For each acceptance criterion, name
> the test that proves it and say whether that test would fail if the feature broke. Look for races,
> work done while holding the lock, and any path that leaves a command waiting forever. Report only
> gaps that affect correctness. Skip style. Do not change any files.

Fix the real gaps and rerun the checks. Then finish with:

- Each criterion and the test that proves it
- Checks that were not run, and why
- The Garage check list, for the user to do on the sim PC

Synthetic voices and the fake server do not prove that it works with the real mic or real Pureplay.
Never say that they do.
