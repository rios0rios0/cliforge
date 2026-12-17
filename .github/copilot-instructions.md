# cliforge

cliforge is a shared Go library providing self-update and platform abstraction for CLI tools that distribute binaries via GitHub Releases. It is consumed by downstream CLI projects via Go module imports. This is a **library**, not a standalone binary -- there is no `main.go` or CLI.

Reference these instructions first. Where they and the code disagree, the code is current.

## Working Effectively

### Bootstrap and Test

- Install dependencies: `go mod download`
- Build (compile check): `go build ./...`
- Run tests: `make test` (preferred) or `go test ./...` for quick checks during development.
- Run linting: `make lint`, not `golangci-lint` directly -- the pipeline targets load the shared configuration before invoking each tool.
- Run security analysis: `make sast`, not `gitleaks`, `semgrep`, `trivy`, `hadolint`, or `codeql` directly, for the same reason.
- Tidy dependencies: `go mod tidy`

### Linting, Testing, and SAST with Makefile

This project uses the [rios0rios0/pipelines](https://github.com/rios0rios0/pipelines) repository for shared CI/CD scripts. The `Makefile` imports these scripts via `SCRIPTS_DIR`. Always use `make` targets:

```bash
make lint    # golangci-lint via pipeline scripts
make test    # unit + integration tests via pipeline scripts
make sast    # CodeQL, Semgrep, Trivy, Hadolint, Gitleaks
```

### Important: This Is a Library

- There is **no `main` package**, no CLI, and no `make build` or `make run` targets.
- Changes must be validated by compiling (`go build ./...`) and running tests (`make test`).
- Any breaking change to exported types or interfaces affects downstream consumer projects.

## Architecture

The project provides two packages, both consumed as library imports:

### Repository Structure

```
cliforge/
├── pkg/
│   ├── platform/
│   │   ├── os.go              # OS interface: Download, Extract, Move, Remove, MakeExecutable
│   │   ├── move_file.go       # moveFile: rename, or a copy finished by a rename when the paths cross volumes
│   │   ├── extract_zip.go     # extractZip: archive/zip through os.Root, regular files only, size-capped
│   │   ├── os_unix.go         # OSUnix: the pure-Go operations plus os.Chmod -- build tag: !windows
│   │   ├── os_windows.go      # OSWindows: the pure-Go operations -- filename convention: windows-only
│   │   └── platform.go        # Info: normalizes runtime.GOOS/GOARCH (Android -> Linux mapping)
│   ├── selfupdate/
│   │   ├── selfupdate.go      # Command: NewCommand(owner, repo, binary, version), Execute(dryRun, force)
│   │   ├── install_binary.go  # installBinary: stage, unique backup, swap, best-effort cleanup
│   │   ├── check_for_updates.go # CheckForUpdates: passive startup version check; the day counts as checked once a lookup answers, at most 5 lookups/day
│   │   ├── update_check_state.go # The check's state under os.UserCacheDir(): success marker and today's attempt count
│   │   ├── github.go          # fetchLatestRelease: GitHub API call, asset matching by {binary}-{version}-{os}-{arch}.{ext}; fetchReleaseFile for checksums.txt and attestation.jsonl
│   │   ├── verify_archive.go  # releaseDigests + verifyArchive: the archive must match the API digest and checksums.txt
│   │   ├── attestation.go     # WithAttestation/AttestationPolicy: the opt-in build-provenance check, planned before the download and run by gh attestation verify after it
│   │   ├── github_cli.go      # gh: found on PATH, 2.51.0 or later, its token checked, always run with GH_HOST=github.com
│   │   ├── version.go         # CompareVersions: semver comparison, "dev" always older, zero-padding
│   │   ├── version_test.go    # Unit tests for CompareVersions
│   │   └── archive.go         # extractArchive: tar (Unix) or platform.OS.Extract, i.e. Go archive/zip (Windows)
│   └── test/
│       ├── doubles/
│       │   ├── os_stub.go     # OSStub: stub implementing platform.OS with configurable errors
│       │   └── os_fault_stub.go  # OSFaultStub: wraps a real platform.OS and fails selected moves/removals
│       └── builders/
│           ├── os_stub_builder.go  # OSStubBuilder: fluent builder for OSStub
│           └── os_fault_stub_builder.go  # OSFaultStubBuilder: fluent builder for OSFaultStub
├── Makefile               # Imports pipeline scripts (lint, test, sast)
├── go.mod                 # Module: github.com/rios0rios0/cliforge
└── .github/
    └── workflows/default.yaml  # CI/CD pipeline: calls the rios0rios0/pipelines go-library workflow, whose extra_test_* inputs add a windows-latest run to its tests stage
```

### Key Types

| Type                | Package      | Purpose                                                                              |
|---------------------|--------------|--------------------------------------------------------------------------------------|
| `OS`                | `platform`   | Interface: `Download`, `Extract`, `Move`, `Remove`, `MakeExecutable`                 |
| `OSUnix`            | `platform`   | Unix implementation: pure-Go move/remove/extract plus `os.Chmod`                    |
| `OSWindows`         | `platform`   | Windows implementation: the same pure-Go move/remove/extract                        |
| `Info`      | `platform`   | Normalizes `runtime.GOOS`/`runtime.GOARCH` (handles Android-to-Linux mapping)        |
| `Command` | `selfupdate` | Main public API: check for updates from GitHub releases, download, verify, replace   |
| `AttestationPolicy` | `selfupdate` | Opt-in build-provenance check: the signer workflow and the first release publishing `attestation.jsonl` |
| `CompareVersions`   | `selfupdate` | Semver comparison; `"dev"` always older; pads unequal-length versions with zeros      |
| `GitHubRelease`     | `selfupdate` | JSON mapping for GitHub release API response                                         |

### Dependency Flow

```
Consumer CLI tool
  -> selfupdate.Command
       -> platform.OS (interface, injected per OS via build tags)
       -> selfupdate.CompareVersions (pure function)
       -> selfupdate.fetchLatestRelease (HTTP + JSON)
       -> selfupdate.releaseDigests / verifyArchive (API digest + checksums.txt, SHA-256)
       -> selfupdate.planAttestation / verifyAttestation (opt-in: gh attestation verify, attestation.jsonl or the API)
       -> logrus (structured logging)
```

## Testing

### Standards

- Unit tests carry no build tag, so a plain `go test ./...` finds them; a `//go:build integration` tag is only for tests that need external infrastructure. CI also runs the suite on `windows-latest`.
- All tests follow **BDD** structure with `// given`, `// when`, `// then` comment blocks.
- Test descriptions use `"should ... when ..."` format via `t.Run()` subtests.
- Unit tests must run in **parallel** using `t.Parallel()` + `t.Run()` unless they mutate process-wide state (e.g. `t.Setenv`).
- All tests use `testify` (`assert`/`require`) -- never bare `t.Error`/`t.Fatal`.

### Test Infrastructure

`pkg/test/doubles/` contains stub implementations:

| Stub     | Implements    |
|----------|---------------|
| `OSStub` | `platform.OS` |
| `OSFaultStub` | `platform.OS` (wraps a real one, fails selected moves/removals) |

`pkg/test/builders/` provides builder-pattern helpers for constructing stubs in tests.

### Running Tests

```bash
make test             # Full test suite via pipeline scripts (preferred)
go test ./...         # Quick compile + test check during development (acceptable)
```

## Validation

### After Making Changes

1. `go build ./...` -- must compile with zero errors
2. `make lint` -- must report 0 issues
3. `make test` -- all tests must pass
4. `make sast` -- should report no new findings

## Common Development Commands

```bash
# Full validation cycle
go build ./... && make lint && make test

# Quick test cycle during development
go test ./...

# Full security + quality gate
make lint && make test && make sast
```

<!-- chlog:start -->
## Changelog (chlog) — MANDATORY

If the repository you are working in uses chlog (a `.chlog.yaml` or `.chlog.yml`
config file, or a `.changes/` directory, exists at the project root), the
following is binding and ALWAYS applies: whenever you make ANY change, you MUST
create a changelog fragment as part of the same change — automatically, without
being asked, before committing.

- Do NOT edit CHANGELOG.md directly; it is generated from fragments.
- Create the fragment with:
  `chlog new --kind <Kind> --body '<past-tense description>'`
- Write an apostrophe inside the single-quoted body as `'\''`.
- Valid kinds: Added, Changed, Deprecated, Removed, Fixed, Security
- Choose the kind that best matches the change (e.g., new feature → Added,
  bug fix → Fixed, behavior change → Changed, removal → Removed, security fix → Security).
- If the change is backward-INCOMPATIBLE with the public API (a breaking
  change), you MUST add the `--breaking` flag:
  `chlog new --kind <Kind> --breaking --body '<past-tense description>'`.
  This is the ONLY thing that triggers a major version bump — the kind alone
  never does (per SemVer, major = incompatible change). When unsure whether a
  change breaks compatibility, ask the user instead of guessing.
- Fragments are YAML files in `.changes/unreleased/`; stage them with your commit.
- `chlog check` fails the build when a fragment is missing — never skip it.
<!-- chlog:end -->
