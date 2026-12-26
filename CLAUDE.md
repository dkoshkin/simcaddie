<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# SimCaddie

SimCaddie is a Go app that runs Pureplay golf software by voice. It ships as one Windows .exe with
Vosk and its model embedded, a local web page for settings, and a tray icon.

For a new feature, or to build or review one from a spec, use the `simcaddie-spec` skill.

## Project map

Check this first: if `cmd/simcaddie/main.go` still prints "nothing to run yet", the app is only partly
ported from its original source. Say so, and ask where that source is before you spec or build on
code that is not here. Porting is its own change: do not mix it with a feature.

Rows with a path under `internal/` have been ported. The others are the original source's names.

| Area | File | Look for |
| --- | --- | --- |
| State and time passing | `internal/app/app.go` | `App`, `Options`, `update`, `tick` |
| Audio and what was heard | `internal/app/listen.go` | `hear`, `heard` |
| Running commands | `internal/app/commands.go` | `run`, `press`, `Entry` |
| Changes from the web page | `internal/app/actions.go` | `actions`, `act` |
| Status page data | `internal/app/state.go` | `State`, `state` |
| Phrases and the Vosk grammar | `internal/phrases/phrases.go`, `constants.go` | `New`, `builder`, `DefaultKeys` |
| Clubs, and matching what was said | `internal/phrases/clubs.go`, `match.go` | `clubPhrases`, `Resolve`, `Find` |
| Aim amounts | `internal/phrases/aim.go`, `internal/app/aim.go` | `Command.Aim`, `aimYards` |
| Pureplay connection | `internal/pureplay/` | `Client`, `Handler`, `decodeEvent`, `subscriptions` |
| Golf rules | `internal/app/game.go`, `club.go` | `onEvent`, `setReadiness`, `linkLost`, `apply` |
| Key presses | `internal/keys/keys.go`, `keys_windows.go` | `parse`, `Check`, `pickGame`, `pressKey` |
| Speech engine | `internal/speech/` | `Start`, `Model`, `Recognizer` |
| Feeding it audio | `internal/app/speech.go` | `runSpeech` |
| Synthetic voices | `internal/app/voices_test.go` | `TestVoices`, `chatter` |
| Microphone and tray | `mic_windows.go`, `tray_windows.go` | `runMic`, `runTray` |
| Settings | `internal/config/config.go` | `Config`, `Load`, `Save`, `KeepOldFolder` |
| Web page | `web.go`, `web/` | `Handler`, `localOnly` |
| Test helpers | `internal/app/app_test.go`, `game_test.go` | `newTestApp`, `play`, `say`, `until` |
| Fake Pureplay | `internal/pureplay/pureplaytest/` | `Game`, `TestServeFakeGame` |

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

- Without the wake word, or its short follow-up window, speech is ignored and never logged.
- The whole sentence must be a command. Talking about a club must not select it.
- When unsure, do nothing and say so. A miss is better than a wrong action.
- Every added phrase is one more to mix up. Add the fewest that work, and check that the model knows
  each word. The app drops a phrase with an unknown word and only logs it.
- Audio never leaves the PC.

### Keys

- Send keys only to Pureplay's own window, never to its launcher, a browser tab or anything else.
- Prefer the Accessory API over a key press when both can do the job.

### Code

- The Windows build needs no C compiler (`CGO_ENABLED=0`) and stays a single .exe. Mac and Linux
  builds use cgo and are only for development.
- App state sits behind one lock. Do slow work such as key presses and network writes outside it.
- Platform code stays in `_windows.go` files, with a stub so other systems still build.
- Prefer the standard library. Ask before adding a dependency.
- Existing settings keep working after an upgrade. Test it with an old `config.json`.
- The web page listens on 127.0.0.1 and answers only local requests.
- Fix lint findings. Do not loosen `.golangci.yaml`, and give every `//nolint` its linter and a reason.
- New files start with the header in `hack/license/license.txt`. Pre-commit adds it if missing.
- Do not commit the .exe, tokens or recordings. Keep the notices in `licenses`.
- Do not use code from Tiger (tiger-pureplay-voice). Its license does not allow it.

## Checks

Run these for every code change:

```bash
devbox run -- make lint
devbox run -- make test             # race detector on, all packages
devbox run -- env GOOS=windows GOARCH=amd64 golangci-lint run
devbox run -- make build-snapshot   # dist/simcaddie_windows_amd64_v1/simcaddie.exe
```

The third command is the only one that lints `_windows.go` files, and CI does not run it. It may
report "possible misuse of unsafe.Pointer" in the system-call code. Compare with `main`: only new
findings count.

The Windows code is compiled and linted here but never run. List what can only be confirmed on the sim
PC, with the real mic and Pureplay, as a "Garage check" for the user.

Also run, when they apply:

| Change | Command |
| --- | --- |
| Timing or connection | `devbox run -- go test -race -count=3 ./...` |
| Dependencies or Go version | `devbox run -- make govulncheck` |
| Suites in `test/e2e` | `devbox run -- make e2e-test` |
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

To try the app without Pureplay, start the fake game and then the app, each in its own terminal:

```bash
devbox run -- env FAKE_GAME=127.0.0.1:9770 go test -run TestServeFakeGame -timeout 0 ./...
devbox run -- go run ./cmd/simcaddie
```

## Commits and PRs

Do not commit, push or release unless asked. When asked:

- Commit and PR titles follow Conventional Commits. `.gitlint` lists the allowed types, and `chore`
  is not one of them.
- PRs are squash merged, so the PR title becomes the changelog entry. Fill in
  `.github/pull_request_template.md`, with the checks and the Garage check under "How Has This Been
  Tested?".
- Never edit `CHANGELOG.md`, tag, or run `make release`. release-please and GoReleaser do that.
