<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# simcaddie

Simcaddie is a Go app that runs Pureplay golf software by voice. It ships for Windows as one file and for
Mac as one `simcaddie.app`, with Vosk and its model embedded, and a local web page for settings. Key presses
only work on Windows so far.

For a new feature, or to build or review one from a spec, use the `simcaddie-spec` skill.

## Project map

| Area | File | Look for |
| --- | --- | --- |
| State and time passing | `internal/app/app.go` | `App`, `Options`, `update`, `tick` (runs each `expire...`) |
| Audio and what was heard | `internal/app/listen.go` | `hear`, `heard`, `answer` |
| Repeating without the wake word | `internal/app/repeat.go` | `heardRepeat`, `checkRepeat`, `CanRepeat` |
| Running commands | `internal/app/commands.go` | `run`, `press`, `Entry`, `fail` |
| Changes from the web page | `internal/app/actions.go` | `actions`, `act` |
| Status page data | `internal/app/state.go` | `State`, `state` |
| Phrases and the Vosk grammar | `internal/phrases/phrases.go`, `constants.go` | `New`, `builder`, `DefaultKeys` |
| Clubs, and matching what was said | `internal/phrases/clubs.go`, `match.go` | `clubPhrases`, `Resolve`, `Find` |
| Aim amounts | `internal/phrases/aim.go`, `internal/app/aim.go` | `Command.Aim`, `aimYards` |
| Pureplay connection | `internal/pureplay/` | `Client`, `Handler`, `session`, `backoff` |
| Pureplay's events and commands | `internal/pureplay/protocol.go` | `gameEvents`, `Event`, `SetClub` |
| Staying connected to it | `internal/app/link.go` | `gameHandler`, `runGame`, `linkLost`, `linkProblem` |
| Sending it commands | `internal/app/send.go` | `command`, `send`, `reply` |
| Pureplay's address | `internal/pureplay/address.go`, `internal/app/address.go` | `Address`, `setPureplay` |
| Golf rules | `internal/app/game.go`, `club.go` | `onEvent`, `setReadiness`, `apply` |
| Key presses | `internal/keys/` | `press`, `screen`, `parse`, `Check`, `pickGame` |
| Speech engine | `internal/speech/` | `Start`, `Model`, `Recognizer` |
| Feeding it audio | `internal/app/speech.go` | `runSpeech`, `listener` |
| Synthetic voices | `internal/app/voices_test.go` | `TestVoices`, `chatter` |
| Microphone and tones | `internal/audio/`, `internal/app/mic.go` | `Mic`, `readBuffers`, `PlayTone`, `micState` |
| Output device | `internal/audio/speaker.go`, `internal/app/speaker.go` | `player`, `watchSpeaker` |
| Tray, menu bar, browser, startup | `internal/desktop/` | `RunTray`, `watchStatus`, `menuLines`, `Startup` |
| Newer versions | `internal/update/`, `internal/app/updates.go` | `Latest`, `pick`, `readNotes`, `runUpdates` |
| Installing them | `install.go` in both, `cmd/simcaddie/restart.go` | `Installer`, `installNewer`, `startAgain` |
| Installing them without a click | `internal/app/auto_update.go` | `isAutoUpdateDue`, `mayAutoUpdate`, `isQuiet` |
| The Mac's `.app` | `hack/macos/`, `.goreleaser.yaml` | `bundle.sh`, `Info.plist` |
| Tray text and icon | `internal/app/tray.go` | `TrayStatus` |
| Calling Windows and macOS | `internal/winapi/`, `internal/macapi/` | `SystemDLL`, `SystemFile`, `Framework`, `Bind` |
| Settings | `internal/config/config.go` | `Config`, `Load`, `Save` |
| Web page | `internal/app/web.go`, `web/` | `Handler`, `localOnly` |
| Starting up | `cmd/simcaddie/main.go` | `parseFlags`, `run`, `serve`, `appOptions` |
| Testing the app | `internal/app/app_test.go`, `game_test.go` | `newTestApp`, `play`, `say`, `until` |
| Test helpers for all packages | `test/helpers/` | `Until`, `Background`, `CaptureLog`, `Words`, `Bag` |
| Fakes for all packages, and the fake Pureplay | `test/fakes/` | `Game`, `Installer`, `TestServeFakeGame` |
| Whole-program tests | `test/e2e/` | `startApp`, `say` |
| Look and footer shared with the website | `internal/app/web/shared.css`, `site/public/shared.css` | `TestSameAsApp` |
| License texts in the app | `legal.go`, `licenses/`, `notices.html` | `License`, `Notices` |
| Website, and its tests | `site/public/`, `site/site_test.go` | `draw`, `play`, `does` |
| Sound of the website's demo | `hack/demo/` | `lines`, `speak` |
| Publishing the website and its previews | `.github/workflows/pages.yaml`, `hack/site/` | `assemble.sh` |

## Tooling

Devbox provides the toolchain, pinned in `devbox.json`, and the make targets wrap it. CI runs the
same targets.

- Run everything as `devbox run -- <command>`, for example `devbox run -- make test`. The prefix is
  not needed if direnv has loaded the environment (`which go` points into `.devbox/`).
- Use a make target when there is one. `devbox run -- make help` lists them.
- Never install tools with brew, `go install` or curl. A missing tool goes in `devbox.json` with
  `devbox add`. Ask first.
- Do not edit the Go version by hand. Use `make go-update-version`.
- After changing imports or `go.mod`, run `make mod-tidy`.
- `make lint` and `make test` rewrite files: both format and run `go fix`, and `make lint` also
  applies lint fixes. Look at `git diff` afterwards.
- Make clears `GOOS` and `GOARCH`, so `GOOS=windows make lint` does not check Windows. Use the
  command under Checks.

## Rules every change keeps

Change one of these only if the user agreed to it, and the spec says so if there is one.

### Golf

- A club picked by hand in Pureplay always wins. Never fight it.
- A club asked for while the ball is moving is for the next shot, and does not carry past that shot.
- Send commands only when Pureplay's `allowedCommands` includes them, for the player who is up on
  this PC. Do not work readiness out from other events.
- Every command ends with a visible result. Nothing stays "waiting" after a disconnect.

### Speech

- Without the wake word, or its short follow-up window, speech is ignored and never logged. The only exception is the
  few seconds after an aim command, "more club" or "less club", in which only those work without it.
- The whole sentence must be a command. Talking about a club must not select it.
- When unsure, do nothing and say so. A miss is better than a wrong action.
- Every added phrase is one more to mix up. Add the fewest that work, and check that the model knows
  each word. The app drops a phrase with an unknown word and only logs it.
- Audio is never saved, and never leaves the PC.

### Keys

- Send keys only to Pureplay's own window, never to its launcher, a browser tab or anything else.
- Prefer the Accessory API over a key press when both can do the job.

### Code

- The Windows and Mac builds need no C compiler (`CGO_ENABLED=0`) and build on any system. The Windows one stays a
  single file, and the Mac one a single `.app` with everything inside. The Mac one calls Vosk
  and AppKit through purego. Linux builds use cgo and are only for development.
- App state sits behind one lock. Do slow work such as key presses and network writes outside it.
- Platform code stays in `_windows.go` files, with a stub so other systems still build.
- Prefer the standard library. Ask before adding a dependency.
- Existing settings keep working after an upgrade. Test it with an old `config.json`.
- The web page listens on 127.0.0.1 and answers only local requests.
- Fix lint findings. Do not loosen `.golangci.yaml`, and give every `//nolint` its linter and a reason.
- Follow the `golang-*` skills, in existing code too. Where they conflict with this file or `.golangci.yaml`, those win.
- New files start with the header in `hack/license/license.txt`. Pre-commit adds it if missing.
- Do not commit the .exe, tokens or recordings. Keep the notices in `licenses`.
- Do not use code from Tiger (tiger-pureplay-voice). Its license does not allow it.

## Checks

Run these for every code change:

```bash
devbox run -- make lint
devbox run -- make test             # race detector on, all packages
devbox run -- env GOOS=windows GOARCH=amd64 golangci-lint run
devbox run -- make build-snapshot   # Windows and Mac binaries in dist/
```

The third command is the only one that lints `_windows.go` files. CI runs it too.

CI also starts the app on Windows, without a microphone, sound or Pureplay. List what can only be confirmed on the sim
PC, with the real mic and Pureplay, as a "Garage check" for the user.

Also run, when they apply:

| Change | Command |
| --- | --- |
| Timing or connection | `devbox run -- go test -race -count=3 ./...` |
| Dependencies or Go version | `devbox run -- make govulncheck` |
| Starting up, the web API or `test/e2e` | `devbox run -- make e2e-test` |
| Before a commit or PR | `devbox run -- make pre-commit` |

`make pre-commit` skips untracked files, so stage new files first. On `main` its branch check fails.

For any change to phrases, the wake word or recognition, run this on `main` and on your branch:

```bash
devbox run -- env FLITE=flite go test -v -count=1 -run TestVoices -timeout 30m ./...
```

Run it in the background, because it takes a minute or more. For one voice, use
`-run TestVoices/slt`. Compare runs of the same command only: the engine adds random noise, so the scores
depend on what ran before in the same process. The test passes whatever the scores are, so read its
output: compare the right, missed and WRONG counts, and the phrases on the WRONG lines. Any new WRONG
result, or any trigger from chatter, fails the change. Devbox provides flite. If `FLITE` is not set the
test skips: report that as not run, never as passed.

To try the app without Pureplay, start it with the fake game. Ctrl+C stops both:

```bash
devbox run -- make run-dev
```

## Commits and PRs

Do not commit, push or release unless asked. When asked:

- Commit and PR titles follow Conventional Commits. `.gitlint` lists the allowed types, and `chore`
  is not one of them.
- Use `site` for the website: the page, its demo and how it is published. It stays out of the release notes.
- PRs are squash merged, so the PR title becomes the changelog entry. Fill in
  `.github/pull_request_template.md`, with the checks and the Garage check under "How Has This Been
  Tested?".
- Never edit `CHANGELOG.md`, tag, or run `make release`. release-please and GoReleaser do that.
