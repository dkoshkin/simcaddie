<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# simcaddie

[![build](https://github.com/dkoshkin/simcaddie/actions/workflows/build.yaml/badge.svg)](https://github.com/dkoshkin/simcaddie/actions/workflows/build.yaml)
[![codecov](https://codecov.io/github/dkoshkin/simcaddie/graph/badge.svg)](https://codecov.io/github/dkoshkin/simcaddie)

Run Pureplay by voice: clubs, aim, mulligans and views.
This is an unofficial app, not affiliated with Pureplay.

Speech is recognized on your PC. Audio is never saved, and never leaves it. Simcaddie only contacts GitHub, to
[look for a newer version](#updates).

See <https://simcaddie.dimitrikoshkin.com> for a short demo.

## Use it

1. Download the file for your computer from the [releases][releases] and start the program. Everything
   is inside that one file. Its page opens at <http://127.0.0.1:8772>.
   - Windows: download the `.exe` and double-click it. Windows may warn that the publisher is unknown,
     because the program is not signed. The `.zip` has the same program with its licenses.
   - Mac: choose the `arm64` zip for Apple silicon and `amd64` for Intel. Unzip it, move `simcaddie.app` to
     Applications and open it. macOS blocks it the first time, because it is not from a paid Apple developer.
     Close that message, then choose "Open Anyway" in System Settings > Privacy & Security. You may have to do
     this again after an update. Simcaddie is then in the menu bar, and not in the Dock. Allow the microphone
     when macOS asks, which is when it is first used.
2. In Pureplay, open Settings > Accessories. Set "Allow apps from" to This PC and turn on
   "Let Apps Change Aim and Club". If simcaddie runs on another computer, see
   [below](#pureplay-on-another-computer) first. When it asks about simcaddie, choose "Aim and club".
3. Choose your microphone in Settings and check that the bars move when you talk. The microphone is only on while
   Pureplay is connected. Before that, choose "Test microphone" to try it. Below it, you can choose where
   simcaddie's sounds play.
4. On Windows, turn on "Start with Windows" in Settings if you want simcaddie to be ready whenever you play. If you
   move the program or download it again, open the new one once.

### Updates

Simcaddie asks GitHub for the latest version when it starts, every hour, and when Pureplay closes. A bar at the top
of the page and the menu of the icon say when there is a newer one, and Settings shows what is new in it. Your settings
are kept in every update.

- Windows: simcaddie downloads the new version, checks it and starts it in the place of the old one by itself. It only
  does this while Pureplay is closed, and no microphone is used. A new version waits until it has been out for 3 days,
  but a fix for the version you have does not. To turn this off, use "Install updates automatically" in Settings. To
  update right away, choose "Update and restart" in Settings, or the update in the menu of the icon. That works any time
  except during a round.
- Mac: download it as you did the first time, quit the old simcaddie and open the new one.

If the new version does not work on Windows, the old one is still next to it, as `simcaddie.before-update.exe`. Delete
`simcaddie.exe` if it is there, and rename the old one to that. If you renamed the program, the names start with yours.
Simcaddie does not install that version by itself again.

GitHub sees your computer's IP address, as with any website. Simcaddie sends nothing about you or your game. To stop it,
turn off "Check for updates" in Settings.

## What to say

Say "hey" and then a command, in one go or with a short pause between them.

| Say | What it does |
| --- | --- |
| "Hey, use driver" | Selects a club. "Using", "switch to" and "give me the" also work, or just the club |
| "Hey, more club" | Selects the next longer club in your bag |
| "Hey, less club" | Selects the next shorter club |
| "Hey, aim a little left" | Moves the aim 2 yards |
| "Hey, aim left" | Moves the aim 5 yards |
| "Hey, aim left ten feet" | Moves the aim by that much. A number by itself is yards |
| "Hey, reset aim" | Goes back to Pureplay's aim |
| "Hey, take a mulligan" | Presses Ctrl+M |
| "Hey, show me the heat map" | Presses Y |

After an aim command, "more club" or "less club", you can say the next one of these without "hey" if you start it
within 5 seconds: "Hey, aim left", "aim a little left", "more club".

The Commands page lists everything, and you can add your own phrases and keys there. The wake word
can be changed in Settings.

Aim amounts are measured where your target is. The Distances page is optional: with your carries,
they are also right when you cannot reach the hole.

Mulligans and views press a key, so Pureplay comes to the front first. If Pureplay runs as
administrator, Windows blocks those keys unless simcaddie does too.

### Pureplay on another computer

Simcaddie can run on another computer on your network, such as a Mac:

1. In Pureplay, open Settings > Accessories and set "Allow apps from" to Your network. It shows the address to use.
2. In simcaddie's Settings, type that address, or the computer's name, under "Pureplay address".

The connection is not encrypted, so only use a network you trust. Mulligans, views and your own keys do not work this
way, because simcaddie can only press keys on the computer it runs on.

### Differences between Windows and Mac

| | Windows | Mac |
| --- | --- | --- |
| Clubs and aim | Yes | Yes |
| Mulligans, views and other keys | Yes | Not yet |
| Microphone | Built in, or the web page | Built in, or the web page. The Mac stays awake while it is on |
| Sounds | On the output device you choose | On the output device you choose |
| Pause and Quit | Click the icon next to the clock | Click the icon in the menu bar |
| Start at login | In Settings | Not yet |
| Settings and a log of the commands it heard | `%AppData%\simcaddie` | `~/Library/Application Support/simcaddie` |
| Speech engine, unpacked on first start | `%LocalAppData%\simcaddie` | `~/Library/Caches/simcaddie` |

## Development

### Prerequisites

- [Devbox][Devbox] (creates the toolchain via Nix)
- [direnv][direnv] (loads the Devbox environment when you enter the repo)

### Setup your Dev Environment

1. Install [Devbox][Devbox]
2. Install [direnv][direnv]
   - run `direnv allow`
3. Install [pre-commit][pre-commit-hooks] git hooks
   - run `pre-commit install`

Tip: to see all available make targets with descriptions, simply run `make`.

### Run

```bash
go run ./cmd/simcaddie
```

On Linux this needs a C compiler, which Devbox provides. The page opens at <http://127.0.0.1:8772>.

To try it without Pureplay, run it with a fake game. Its settings are in `.dev`, apart from your own:

```bash
make run-dev                               # Ctrl+C stops both
curl "http://127.0.0.1:9770/shot?club=8"   # set up a shot; /hit and /choose?club=9 also work
```

### Test

```bash
make test
```

### E2E tests

```bash
make e2e-test
```

This runs the [Ginkgo][Ginkgo] suites in `test/e2e` that have the `e2e` build tag.

### Website

The site is plain HTML in `site/public`, so open `site/public/index.html` to see it. Merging to `main` publishes it with
the `pages` workflow. A pull request from this repo that changes it gets a comment with a link to a preview.

The voice in the demo is made with Gemini. To change what is said, edit `hack/demo/main.go` and the page, and run
`GEMINI_API_KEY=... go run ./hack/demo`.

### Build

```bash
make build-snapshot
```

This builds the Windows program and a `simcaddie.app` for each kind of Mac into `./dist`. No C compiler is needed.

### Lint

```bash
make lint
```

### Pre-commit

```bash
make pre-commit
```

## Releases

[release-please-action][release-please-action] keeps a release PR open with the changes since the last release.
Merging it creates the tag, and [GoReleaser][GoReleaser] attaches the `.exe` and a zip
for Windows, and a zip for each kind of Mac, to the GitHub release.

On Windows, players get a release by itself after 3 days. A patch, such as 0.3.1 for someone on 0.3.0, arrives within
about an hour. To take a bad release back, mark it as a pre-release, and then release a fix:

```bash
gh release edit v0.3.0 --prerelease
```

Pull requests are squash merged and their titles must follow [Conventional Commits][conventional-commits].

## Repository Configuration

The workflows use these Actions secrets, set in `Settings` > `Secrets and variables` > `Actions`:

| Secret | Used for |
| --- | --- |
| `CODECOV_TOKEN` | Uploading coverage to [Codecov][Codecov] |
| `DEPENDENCY_AUTOMATION_TOKEN` | Opening Devbox update PRs. A [PAT][Github-PAT] with read and write access to Contents, Pull Requests and Issues |
| `GIT_SSH_SIGNING_PRIVATE_KEY` | Signing the commits in Devbox update PRs |
| `GIT_USER_NAME`, `GIT_USER_EMAIL` | The author of those commits |

Dependabot updates GitHub Actions and Go modules, and the `devbox-dependencies-update` workflow updates Devbox packages
and Go.

The ruleset for `main` and `release/**/*` requires signed commits, a pull request and these checks:

- build / build
- lint / gha
- lint / go
- pre-commit / pre-commit
- unit-tests / unit-tests
- govulncheck / govulncheck
- codeql / analyze (go)
- e2e-tests / e2e-tests

## License

Apache License 2.0, see [`LICENSE`](LICENSE). It includes software by others, under their own terms (see
[`licenses`](licenses)):

- [Vosk][Vosk] 0.3.45 (0.3.42 on Mac) and its small US English model, by Alpha Cephei: Apache License 2.0. The Windows
  build of Vosk contains OpenBLAS and CLAPACK (BSD 3-Clause) and libf2c (its own license). It comes with the GCC runtime
  libraries (GPL 3.0 with the runtime library exception) and winpthreads (MIT and BSD 3-Clause).
- [purego][purego], in the Mac build: Apache License 2.0. Parts of it come from Go (BSD 3-Clause).
- Archivo font: SIL Open Font License.

[Devbox]: https://www.jetify.com/docs/devbox/installing-devbox
[direnv]: https://direnv.net/
[pre-commit-hooks]: https://pre-commit.com/#3-install-the-git-hook-scripts
[release-please-action]: https://github.com/googleapis/release-please-action
[Ginkgo]: https://onsi.github.io/ginkgo/
[GoReleaser]: https://goreleaser.com/
[conventional-commits]: https://www.conventionalcommits.org/en/v1.0.0/
[Codecov]: https://about.codecov.io/
[Vosk]: https://alphacephei.com/vosk
[purego]: https://github.com/ebitengine/purego
[releases]: https://github.com/dkoshkin/simcaddie/releases
[Github-PAT]: https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens
