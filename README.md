<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# SimCaddie

[![build](https://github.com/dkoshkin/simcaddie/actions/workflows/build.yaml/badge.svg)](https://github.com/dkoshkin/simcaddie/actions/workflows/build.yaml)
[![codecov](https://codecov.io/github/dkoshkin/simcaddie/graph/badge.svg)](https://codecov.io/github/dkoshkin/simcaddie)

Run Pureplay by voice: clubs, aim, mulligans and views.
This is an unofficial app, not affiliated with Pureplay.

Speech is recognized on your PC. Audio never leaves it.

## Use it (Windows)

1. Double-click `simcaddie.exe`. Everything is inside that one file. On first start it unpacks
   the speech engine to `%LocalAppData%\SimCaddie`. Its page opens at <http://127.0.0.1:8772>.
   Windows may warn that the publisher is unknown, because the program is not signed.
2. In Pureplay, open Settings > Accessories. Set "Allow apps from" to This PC and turn on
   "Let Apps Change Aim and Club". When it asks about SimCaddie, choose "Aim and club".
3. Choose your microphone in Settings and check that the bars move when you talk.

## What to say

Say "hey" and then a command, in one go or with a short pause between them.

| Say | What it does |
| --- | --- |
| "Hey, use driver" | Selects a club. "Using", "switch to" and "give me the" also work, or just the club |
| "Hey, aim a little left" | Moves the aim 2 yards |
| "Hey, aim left" | Moves the aim 5 yards |
| "Hey, aim left ten feet" | Moves the aim by that much. A number by itself is yards |
| "Hey, reset aim" | Goes back to Pureplay's aim |
| "Hey, take a mulligan" | Presses Ctrl+M |
| "Hey, show me the heat map" | Presses Y |

The Commands page lists everything, and you can add your own phrases and keys there. The wake word
can be changed in Settings.

Aim amounts are measured where your target is. The Distances page is optional: with your carries,
they are also right when you cannot reach the hole.

Mulligans and views press a key, so Pureplay comes to the front first. If Pureplay runs as
administrator, Windows blocks those keys unless SimCaddie does too.

The icon next to the clock has Pause, Start with Windows and Quit. Settings and a log of the
commands it heard are in `%AppData%\SimCaddie`.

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

On a Mac this needs Xcode's command line tools. The page opens at <http://127.0.0.1:8772>.

To try it without Pureplay, start the fake game first, in another terminal:

```bash
FAKE_GAME=127.0.0.1:9770 go test -run TestServeFakeGame -timeout 0 ./...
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

This runs the [Ginkgo][Ginkgo] suites in `test/e2e` that have the `e2e` build tag. There are none yet.

### Build

```bash
make build-snapshot
```

This cross-compiles the Windows binary into `./dist`. No C compiler is needed.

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
Merging it creates the tag, and [GoReleaser][GoReleaser] attaches a zip with `simcaddie.exe` to the GitHub release.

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
  build of Vosk comes with the GCC runtime libraries (GPL with the runtime library exception) and winpthreads (MIT).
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
[Github-PAT]: https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/managing-your-personal-access-tokens
