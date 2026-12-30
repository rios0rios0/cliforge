# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

This file is not edited by hand. Every change writes its own fragment under
`.changes/unreleased/` with [chlog](https://github.com/luizjhonata/chlog), and a release compiles
the pending fragments into a version section here — so two branches each adding an entry no
longer touch the same lines, and a rebase that used to conflict on this file now conflicts on
nothing.

## [Unreleased]

## [0.7.1] - 2026-12-30

### Changed

- changed the Go module `github.com/rios0rios0/testkit` from `v0.3.11` to `v0.4.0`

## [0.7.0] - 2026-12-23

### Added

- added `.github/CODEOWNERS` naming `@rios0rios0` the code owner of every path, so the code-owner review the default branch requires needs the owner's approval

## [0.6.0] - 2026-12-17

### Added

- added an opt-in build-provenance check to self-update: with `WithAttestation`, `gh attestation verify` has to prove that the release workflow built the archive on a GitHub-hosted runner before anything is installed, from the `attestation.jsonl` the release publishes, with no token, or through the GitHub API when gh holds one; `<BINARY>_ATTESTATION` (`auto`, `require` or `skip`) decides what happens when gh cannot verify it, and a release from `BundledSince` on is refused when its `attestation.jsonl` cannot be downloaded and gh holds no token

### Changed

- changed the Go module `github.com/rios0rios0/testkit` from `v0.3.10` to `v0.3.11`
- exempted the `0755` mode `MakeExecutable` gives an installed binary from gosec G302, which golangci-lint `2.16.0`, pinned by the shared pipelines on 2026-12-17, reports on it: an installed program has to stay executable by everyone who runs it

## [0.5.6] - 2026-12-16

### Changed

- changed the Go modules `github.com/rios0rios0/testkit` from `v0.3.9` to `v0.3.10` and `golang.org/x/sys` from `v0.50.0` to `v0.51.0`
- changed the Go version from `1.27.4` to `1.27.5`

## [0.5.5] - 2026-12-09

### Changed

- refreshed `AGENTS.md`, `.github/copilot-instructions.md` and the code-review skill to describe the Windows test run as an input of the shared pipeline, require `make lint` / `make sast` over direct tool calls, and drop restated code details and test-description rules for layers this library does not have
- updated the shared ignore rules of `rios0rios0/pipelines` in `.gitignore`

## [0.5.4] - 2026-11-18

### Changed

- changed the Go module `github.com/rios0rios0/testkit` from `v0.3.8` to `v0.3.9`

## [0.5.3] - 2026-11-16

### Changed

- changed the Go module `github.com/rios0rios0/testkit` from `v0.3.6` to `v0.3.8`
- changed the Go module `go.yaml.in/yaml/v3` from `v3.0.5` to `v3.0.6`
- changed the Go module `golang.org/x/sys` from `v0.49.0` to `v0.50.0`
- changed the Go version from `1.27.3` to `1.27.4`
- changed the Windows test run into an input of the shared Go pipeline (`extra_test_*`), so `tests > test:windows` runs in its tests stage, after the security stage and before delivery, instead of as a job of its own that started at once beside the first stage; the check is now reported as `default / go / tests > test:windows`
- moved the agent instructions from `CLAUDE.md` to `AGENTS.md`, keeping a `CLAUDE.md` that imports it
- refreshed `AGENTS.md`, `.github/copilot-instructions.md` and the code-review skill to point at `AGENTS.md` instead of `CLAUDE.md`, explain where the `make` targets come from, and add the archive-verification step to the Copilot dependency flow

## [0.5.2] - 2026-10-21

### Changed

- changed the Go module `github.com/rios0rios0/testkit` from `v0.3.5` to `v0.3.6`
- changed the Go version from `1.27.2` to `1.27.3`
- exempted the deliberately sequential test that updates a running binary from the `paralleltest` linter newly enabled by the shared golangci-lint configuration

## [0.5.1] - 2026-10-14

### Changed

- changed the Go module `github.com/rios0rios0/testkit` from `v0.3.4` to `v0.3.5`
- changed the Go module `golang.org/x/sys` from `v0.48.0` to `v0.49.0`
- changed the Go version from `1.27.1` to `1.27.2`

## [0.5.0] - 2026-10-07

### Added

- added verification of the release archive before `Execute` installs it: its SHA-256 must match the digest GitHub reports for the asset and the asset's line in the release's `checksums.txt`, and a mismatch, a `checksums.txt` that leaves the archive out, or a release stating neither stops the update before the running binary is touched

## [0.4.7] - 2026-10-05

### Changed

- changed `OSUnix` and `OSWindows` to move, remove and unzip files in Go instead of running `mv`, `rm`, `unzip`, `move`, `del` and PowerShell: a move across volumes becomes a copy finished by a rename, so the destination always becomes a new file, and a zip entry can no longer land outside the destination directory
- changed the unit tests to carry no build tag, so a plain `go test ./...` runs them, and added a `windows-latest` CI job that runs the suite on Windows, where the self-update code paths had never executed

### Fixed

- fixed `self-update` on Windows, which could not succeed: the download was saved without the `.zip` extension that PowerShell's `Expand-Archive` requires, and the swap ran `move` and `del`, which are `cmd.exe` builtins with no executable behind them. Extraction and the swap now run in Go, the new binary is staged beside the running one before the swap, and every backup gets a unique name, so an update succeeds even while an earlier release still runs from its backup, as a detached daemon does
- fixed the passive update check spending the day's check before its lookup returned, so a command that exits within milliseconds printed no notice and suppressed it for the rest of the day: the day now counts as checked only once a lookup has answered, and no more than 5 lookups start in a day while none answers, which keeps short-lived callers such as health probes from becoming one API call per run. The lookup is now skipped, instead of running on every invocation, when the state under the user's cache directory cannot be used, and a binary name such as `..` can no longer place that state outside the cache directory

## [0.4.6] - 2026-09-09

### Changed

- changed the Go module dependencies to their latest versions

## [0.4.5] - 2026-09-08

### Changed

- changed both `chlog new` examples in the AI-assistant instruction block of `CLAUDE.md` and `.github/copilot-instructions.md` to `--body '<past-tense description>'`: changelog bodies here are written in simple past tense, and the body is single-quoted because it carries backticks that a double-quoted shell argument would command-substitute, and added the line telling the reader to write an apostrophe inside the single-quoted body as `'\''`, since bodies here carry possessives, and switched the 4 other hand-written `chlog new` examples in `CONTRIBUTING.md`, `.github/pull_request_template.md`, `.github/pull_request_template/default.md`, and `.github/skills/code-review/SKILL.md` to the same single-quoted body argument

## [0.4.4] - 2026-09-03

### Changed

- changed the Go module dependencies to their latest versions

## [0.4.3] - 2026-09-02

### Changed

- changed the Go version to `1.27.1` and updated all module dependencies

## [0.4.2] - 2026-08-29

### Changed

- changed the Go module dependencies to their latest versions

## [0.4.1] - 2026-08-28

### Changed

- changed the Claude workflows to call the reusable workflows in `rios0rios0/pipelines` instead of `rios0rios0/.github`, which is where every other reusable workflow and composite action already lives, and renamed them to `claude-review.yaml` and `claude-mention.yaml`, matching the `reusable-claude-review.yaml` / `reusable-claude-mention.yaml` definitions they call
- changed the Go module dependencies to their latest versions

### Fixed

- changed the Claude workflow callers to single-quote every `types:` sequence entry, per the account YAML standard, and renamed the changelog fragment added by the previous change to chlog's documented `<unix-nanoseconds>-<four hex characters>.yaml` form -- its former suffix was not hexadecimal. The mention workflow is now named `Claude Mention` with a matching `claude-mention` job id.
- restored the `.changes/unreleased/` directory with a `.gitkeep`, so the release tooling keeps recognising this project as [chlog](https://github.com/luizjhonata/chlog)-based after a release consumes the last fragment. Git tracks files rather than directories, so the bump commit that removed the final fragment removed the directory too, and the next run read the empty `[Unreleased]` section as "nothing to release"
- restored the `id-token: write` permission on both Claude workflow callers. Without it the caller grants less than the reusable workflow declares, which GitHub rejects before the job starts -- runs ended in `startup_failure`. The action needs the scope because `setupGitHubToken()` exchanges a GitHub OIDC token for the GitHub App token it posts with, unless a `github_token` is passed explicitly.

### Removed

- removed the unused `id-token: write` permission from the Claude workflow callers, and changed `claude-review.yaml`'s display name to `Claude Review` so it matches its file name and its `Claude Mention` sibling. `anthropics/claude-code-action` needs `id-token: write` only for workload identity federation or the Bedrock / Vertex / Foundry OIDC paths; these authenticate with `claude_code_oauth_token`, so the scope allowed minting OIDC tokens for any audience without ever being used.

## [0.4.0] - 2026-08-26

### Added

- added a tailored `code-review` skill under `.github/skills/` so GitHub Copilot reviews changes against the [rios0rios0/guide](https://github.com/rios0rios0/guide/wiki) standards and this repository's own load-bearing invariants

### Changed

- changed the changelog to [chlog](https://github.com/luizjhonata/chlog) fragments: a change now writes its own YAML file under `.changes/unreleased/` through `chlog new --kind <Kind> --body "..."`, and `CHANGELOG.md` is GENERATED from them at release time by `chlog batch auto && chlog merge`. That is the one thing a single shared file cannot do — two branches each adding an entry no longer touch the same lines, so a rebase that used to conflict on `CHANGELOG.md` now conflicts on nothing. The `[Unreleased]` section was empty, so nothing had to be carried across. AutoBump already reads the fragments directly, so the release flow is unchanged.
- changed the Go module dependencies to their latest versions

### Fixed

- fixed the `main` pipeline, which every repository's `sast:gitleaks` job had been failing since the code-review skill landed: the skill's own security bullet listed credential prefixes verbatim to warn against writing them, and the scanner's second pass matches those prefixes on their own, so the warning tripped the rule it was describing. The bullet now names the vendors instead, and the commit that carried the original wording is allowlisted by fingerprint in `.gitleaksignore`, because the scan walks the whole history reachable from `HEAD` and no edit at the tip can clear a past commit. No credential was ever committed.

## [0.3.19] - 2026-08-25

### Changed

- changed the Go module dependencies to their latest versions

## [0.3.18] - 2026-08-24

### Changed

- changed the Go module dependencies to their latest versions
- changed the Go version to `1.27.0` and updated all module dependencies

## [0.3.17] - 2026-08-17

### Changed

- changed the Go module dependencies to their latest versions

## [0.3.16] - 2026-08-16

### Changed

- changed the Go module dependencies to their latest versions

## [0.3.15] - 2026-08-15

### Changed

- changed the Go version to `1.26.6` and updated all module dependencies

### Security

- changed the update-check marker directory mode from `0o750` to `0o700`, removing group access from a directory that is private to the current user

## [0.3.14] - 2026-07-14

### Changed

- changed the Go module dependencies to their latest versions

## [0.3.13] - 2026-07-13

### Changed

- changed the Go module dependencies to their latest versions

## [0.3.12] - 2026-07-10

### Changed

- changed the Go version to `1.26.5` and updated all module dependencies

### Security

- replaced `secrets: inherit` with an explicit `CLAUDE_CODE_OAUTH_TOKEN` secret in the Claude workflow callers, following the least-privilege principle

## [0.3.11] - 2026-06-09

### Changed

- changed the Go module dependencies to their latest versions

## [0.3.10] - 2026-06-03

### Changed

- changed the Go version to `1.26.4` and updated all module dependencies

## [0.3.9] - 2026-05-25

### Changed

- refreshed `CLAUDE.md` and `.github/copilot-instructions.md` to correct `OSUnix` description (`unzip`, not `tar`; `os.Chmod`, not shell `chmod`)

## [0.3.8] - 2026-05-22

### Changed

- changed the Go module dependencies to their latest versions

## [0.3.7] - 2026-05-19

### Changed

- changed the Go module dependencies to their latest versions
- refreshed `CLAUDE.md` and `.github/copilot-instructions.md` to fix `go test` commands (added missing `-tags unit` flag) and correct `os_windows.go` build-constraint description

## [0.3.6] - 2026-05-08

### Changed

- changed the Go version to `1.26.3` and updated all module dependencies

## [0.3.5] - 2026-04-29

### Changed

- changed the Go module dependencies to their latest versions

## [0.3.4] - 2026-04-28

### Changed

- refreshed `CLAUDE.md` and `.github/copilot-instructions.md` to document the daily update-check throttle via marker file added in v0.3.3

## [0.3.3] - 2026-04-23

### Changed

- changed `CheckForUpdates` to throttle the GitHub API call to once per day across all CLI invocations by persisting a `last_update_check` marker file under the user's cache directory (`os.UserCacheDir()`)

## [0.3.2] - 2026-04-16

### Changed

- changed the Go module dependencies to their latest versions

## [0.3.1] - 2026-04-15

### Changed

- changed the Go version to `1.26.2` and updated all module dependencies

## [0.3.0] - 2026-04-14

### Added

- added `CheckForUpdates` method for automatic version checking on CLI startup
- added `ShouldCheckForUpdates` function to skip checks when binary was modified today

### Changed

- changed the Go module dependencies to their latest versions

## [0.2.0] - 2026-04-03

### Added

- added CI/CD workflow, Makefile, contributing guide, and copilot instructions
- added test infrastructure with `OSStub` double and `OSStubBuilder`
- added unit tests for `CompareVersions` function

### Changed

- changed `PlatformInfo` to `Info` and `SelfUpdateCommand` to `Command` to avoid Go stuttering lint violations
- changed project structure to use `pkg/` directory for CI pipeline compatibility

## [0.1.0] - 2026-04-01

### Added

- added `CompareVersions` for semantic version comparison
- added `platform` package with cross-platform OS abstraction (Unix/Windows)
- added `selfupdate` package with parameterized self-update command for GitHub releases

### Changed

- changed the Go module dependencies to their latest versions

