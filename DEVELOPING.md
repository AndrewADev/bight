# Developing

## Prerequisites

- Go (see `go.mod` for minimum version)
- [prek](https://github.com/j178/prek) — a faster drop-in for `pre-commit` (`pre-commit` also works if preferred)
- [task](https://taskfile.dev/installation/) — task runner used for release workflows

## Setup

```bash
prek install   # or: pre-commit install
```

## Pre-commit hooks

This repo uses [`prek`](https://github.com/j178/prek) to run pre-commit hooks defined in `.pre-commit-config.yaml`. The config is fully compatible with [`pre-commit`](https://pre-commit.com) if you prefer that instead.

Hooks run automatically on `git commit`, or manually with:

```bash
prek run --all-files
```

## Commit messages

Commit messages follow [Angular commit conventions](https://github.com/angular/angular/blob/main/CONTRIBUTING.md#commit). Lint a message with:

```bash
conform enforce --commit-msg-file .git/COMMIT_EDITMSG
```

## Scenario tests

`scenario_test.go` runs the scripts in `testdata/script/` against a `git` binary, by default the one on `PATH`. Each script is a [`testscript`](https://pkg.go.dev/github.com/rogpeppe/go-internal/testscript) file: commands at the top, fixture files below. `bight` is available to scripts as a command, and the hook written by `bight install` calls that same build. Every script runs once per git profile, as `TestScenarios/<profile>/<script>`.

```bash
go test .                                                        # all scenarios
go test . -run 'TestScenarios/current/checkout_detached' -v      # one scenario, with its transcript
```

Each run gets its own work directory (`$WORK`) with `HOME` at `$WORK/home`. User and system git config are not read; `user.name` and `user.email` are fixed. Without `git` on `PATH` the suite is skipped; with `BIGHT_TEST_REQUIRE_GIT=1` (set in CI) it fails.

### Git versions

The suite runs the `git` found on `PATH`. `BIGHT_TEST_GIT` selects another binary, as a path or a command name; scripts keep calling `git`, which resolves to that binary. A set `GIT_EXEC_PATH` reaches the scripts, for a git build that runs outside its install prefix.

```bash
BIGHT_TEST_GIT=/usr/bin/git go test .            # Apple Git on macOS
BIGHT_TEST_GIT=~/src/git/bin-wrappers/git go test .   # a git source tree after `make`
tools/scenario-container.sh ubuntu:22.04         # the git package of a distribution image (needs Docker)
```

`tools/scenario-container.sh <image>` cross-compiles the test binary, installs `git` in the container with `apt-get`, `apk` or `dnf` and runs the binary there. Arguments after the image go to the test binary, for example `-test.run TestScenarios/current/checkout_detached -test.v`.

Each run prints one line with the version and path of the git under test, such as `scenario tests: git version 2.34.1 (/usr/bin/git)`. `go test .` shows it with `-v` or on failure; `go test` without a package argument and the container script always show it.

`minGitVersion` in `scenario_test.go` is the oldest release the suite accepts; an older git fails `TestScenarios`. Its zero value accepts every release.

Git older than 2.31 does not read `GIT_CONFIG_COUNT`, so a profile with `config` entries is skipped there; the commit identity comes from `GIT_AUTHOR_*` and `GIT_COMMITTER_*`.

In CI the `Scenarios` job of `.github/workflows/ci.yml` runs the suite once per entry of its `matrix.include` list. To add a version, add an entry there:

```yaml
- git: "2.39"        # label in the job name
  image: debian:12   # image whose git package has that version
```

`optional: true` keeps a failing entry from failing the workflow. The `Checks` job covers the runner's own git and prints its version in the `Test` step.

### Coverage

The scenarios run bight in a subprocess. `go test -cover ./cmd` counts only what the `cmd` unit tests call in-process; the merged figure comes from measuring all packages in one run:

```bash
go test -coverpkg=./... -coverprofile=cover.out ./...
go tool cover -func=cover.out
```

### Adding a scenario

Create `testdata/script/<behavior>.txtar`, named for the behavior it checks:

```
# A branch checkout renders a template var from the branch name.
exec git init repo
cd repo
exec git commit --allow-empty -m init
exec bight install

exec git checkout -b feat-login
grep '^DB_NAME="app_feat-login"$' .env

-- repo/.bight.yml --
project: app
env_files:
  - path: .env
    vars:
      - name: DB_NAME
        strategy: template
        on: checkout
```

- Scripts start in `$WORK`; keep the repository in a subdirectory (`repo/`) so worktrees and `HOME` sit beside it.
- Git prints hook output on stderr: assert on bight's checkout messages with `stderr`.
- Create branches by name instead of relying on the initial branch name, which depends on the profile.
- `testscript` provides the commands `exec`, `grep`, `cmp`, `exists`, `cp` and others; its package docs list them.
- `scenario_test.go` adds three things to that set:
  - the condition `[git:<major>.<minor>]`, true when the installed git is that release or newer. `[!git:2.48] skip 'reason'` skips a script that uses a git feature added in 2.48.
  - the condition `[temp-in-repo]`, true when the directory holding `$WORK` lies inside a git repository. Scripts that run bight outside any repository skip on it.
  - the command `append <file> <source>`, which adds the content of `source` to the end of `file`.

### Adding a git profile

Add an entry to `gitProfiles` in `scenario_test.go` with a name, environment variables for git (`env`) and git config entries (`config`, exported through `GIT_CONFIG_COUNT`). Every script then also runs under the new profile.

## Command docs

Per-command reference under `docs/commands/` is generated from the cobra command tree. Regenerate after changing the public-facing interface:

```bash
task docs   # or: go generate ./...
```

The generator lives at `tools/docgen/main.go`.

## Docs site

The `Pages` workflow publishes https://andrewadev.github.io/bight/ on every push to `main` that touches the README, changelog, `docs/`, or the build script. The site is assembled by `tools/build-site.sh`: the README becomes `index.md`, `docs/commands/` is copied as-is, and `llms-full.txt` is concatenated from the same sources. Every `.md` page also gets a rendered `.html` sibling (via pandoc and `tools/site-links.lua`, which points relative `.md` links at the `.html` versions), so browsers get HTML while `llms.txt` links to the Markdown. `docs/llms.txt` is hand-maintained; update it when pages are added or renamed.

Build locally (requires [pandoc](https://pandoc.org/installing.html)):

```bash
task site   # writes dist/site/
```

## Preview builds

The `Preview` workflow builds per-platform binaries for an open PR and uploads them as artifacts, so reviewers can try the changes without a Go toolchain. It can be dispatched from Actions → Preview → Run workflow, or via the helper task:

```bash
task preview-build -- 42   # dispatch the Preview workflow for PR #42
```

The task passes the PR title along so runs are labeled `Preview PR #42: <title>` in the Actions list. When the build finishes, the workflow posts a comment on the PR with download instructions and updates that same comment on later runs.

Requires `gh` CLI authenticated with write access to the repo.

Once the run completes, anyone with read access can download the artifact for their platform with `task preview-fetch -- 42` (see the README).

## Releasing

Releases are triggered by pushing a semver tag. The CI workflow builds 5-platform binaries and publishes a GitHub release. The release notes are the matching version section extracted from `CHANGELOG.md` (the single source of truth), so the changelog must be committed before tagging.

Prerequisites: [`git-cliff`](https://git-cliff.org/docs/installation).


```bash
# 0. Optionally, verify next calculated version is as expected
task next-version
```

```bash
# 1. Update CHANGELOG.md and stage the release commit
task changelog -- v0.2.0
task release-commit -- v0.2.0

# 2. Tag and push
task tag -- v0.2.0
```

CI will publish the release automatically once the tag is pushed.

### Versioning

Format: `v0.MINOR.PATCH` (major is pinned at `0` until the config schema and CLI are stable).

- **Minor bump** (`v0.2.0 → v0.3.0`): **may include breaking changes** to `.bight.yml` or the CLI interface.
- **Patch bump** (`v0.2.0 → v0.2.1`): bug fixes only, no breaking changes.
