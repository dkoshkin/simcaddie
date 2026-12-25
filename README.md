<!--
 Copyright 2026 Dimitri Koshkin. All rights reserved.
 SPDX-License-Identifier: Apache-2.0
 -->

# SimCaddie

[![build](https://github.com/dkoshkin/simcaddie/actions/workflows/build.yaml/badge.svg)](https://github.com/dkoshkin/simcaddie/actions/workflows/build.yaml)
[![codecov](https://codecov.io/github/dkoshkin/simcaddie/graph/badge.svg)](https://codecov.io/github/dkoshkin/simcaddie)

Run Pureplay by voice: clubs, aim, mulligans and views.
This is an unofficial app, not affiliated with Pureplay.

> The app is still being ported. It runs with the web page's microphone, but it cannot press keys, play sounds, use the
> Windows microphone or show a tray icon yet.

## Prerequisites

- [Devbox][Devbox] (creates the toolchain via Nix)
- [direnv][direnv] (loads the Devbox environment when you enter the repo)

## Setup your Dev Environment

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
