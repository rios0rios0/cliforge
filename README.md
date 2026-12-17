<h1 align="center">cliforge</h1>
<p align="center">
    <a href="https://github.com/rios0rios0/cliforge/releases/latest">
        <img src="https://img.shields.io/github/release/rios0rios0/cliforge.svg?style=for-the-badge&logo=github" alt="Latest Release"/></a>
    <a href="https://github.com/rios0rios0/cliforge/blob/main/LICENSE">
        <img src="https://img.shields.io/github/license/rios0rios0/cliforge.svg?style=for-the-badge&logo=github" alt="License"/></a>
    <a href="https://pkg.go.dev/github.com/rios0rios0/cliforge"><img src="https://img.shields.io/badge/go-reference-007d9c?style=for-the-badge&logo=go" alt="Go Reference"/></a>
</p>

Shared Go library providing self-update and platform abstraction for CLI tools that distribute binaries via GitHub Releases.

## Features

- **Self-Update**: Check for and install updates from GitHub Releases with dry-run, force, and interactive confirmation support. Passive `CheckForUpdates` startup checks look at most once a day, and a day only counts as checked once a lookup has answered, so a command that exits before its lookup returns leaves the check to the next one; no more than 5 lookups start in a day, and none at all when the state under the user's cache directory cannot be kept
- **Platform Abstraction**: Cross-platform file operations for download, extract, move, and permissions, in pure Go on Unix and Windows alike: moves fall back to a copy across volumes, and zip extraction refuses entries that would land outside the destination
- **Verified downloads**: the release archive is checked against the SHA-256 digest GitHub reports for it and against its line in the release's `checksums.txt` before anything is extracted, and a release that states neither is refused
- **Build provenance (opt-in)**: with `WithAttestation`, the GitHub CLI also has to prove that the tool's release workflow built the archive on a GitHub-hosted runner, from the release's `attestation.jsonl` with no token, or through the GitHub API when gh holds one; an archive gh does not verify is never installed, and `<BINARY>_ATTESTATION` (`auto`, `require` or `skip`) decides what happens when gh cannot verify it
- **Safe binary replacement**: the new release is staged beside the running binary and swapped in with renames, under a unique backup name, so an update succeeds on Windows even while an earlier release is still running
- **Version Comparison**: Semantic version comparison with dev-build awareness

## Installation

```bash
go get github.com/rios0rios0/cliforge
```

## Usage

```go
import "github.com/rios0rios0/cliforge/pkg/selfupdate"

cmd := selfupdate.NewCommand("owner", "repo", "binary-name", currentVersion)
err := cmd.Execute(dryRun, force)
```

The self-update command expects release assets named `{binary}-{version}-{os}-{arch}.tar.gz` (`.zip` on Windows), which matches the GoReleaser default naming convention.

Before it extracts an archive, it checks the archive's SHA-256 against every digest the release states for it:
- the `digest` GitHub computed when the asset was uploaded, which the release API reports;
- the archive's line in the `checksums.txt` GoReleaser publishes beside it (`<sha256>  <file>`).

A mismatch with either one, a `checksums.txt` that leaves the archive out, and a release that states neither all stop the update before the running binary is touched.

### Build Provenance

When the releases are built and attested by a workflow, such as the `go-binary.yaml` workflow of
[rios0rios0/pipelines](https://github.com/rios0rios0/pipelines), an update can verify the build
provenance of the archive as well. Opt in once the releases are attested:

```go
cmd := selfupdate.NewCommand("owner", "repo", "binary-name", currentVersion).
	WithAttestation(selfupdate.AttestationPolicy{
		SignerWorkflow: "rios0rios0/pipelines/.github/workflows/go-binary.yaml",
		BundledSince:   "1.10.0",
	})
```

- `SignerWorkflow` is the workflow that builds and attests every release, as `--signer-workflow`
  takes it.
- `BundledSince` is the first release that publishes its attestation as `attestation.jsonl`, or
  empty when none is known to.

Once the digests match, the update runs `gh attestation verify <archive> --repo owner/repo
--signer-workflow <SignerWorkflow> --deny-self-hosted-runners` (GitHub CLI 2.51.0 or later, run
with `GH_HOST=github.com`) and installs nothing gh does not verify. gh reads the attestation from
the release's `attestation.jsonl` (`--bundle`), which needs no token and no request to the GitHub
API. A release without that file is verified through the API only when gh holds a token for
github.com (`GH_TOKEN`, `GITHUB_TOKEN` or `gh auth login`). Without one, gh would share the 60
requests an hour GitHub allows an address with the release lookup, and a lookup refused for that
limit fails the verification as a forged archive does.

When gh cannot verify the archive, because it is missing or older than 2.51.0, or because the
release has no `attestation.jsonl` and gh holds no token, the variable `<BINARY>_ATTESTATION`
decides. Its name is the binary's in upper case, with `_` for every other character:
`AUTOBUMP_ATTESTATION` for `autobump`, which its `install.sh` reads too.

| Value            | When gh cannot verify the archive                                                                                                                                                   |
|------------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `auto` (default) | warns and installs on the digests alone, except a release from `BundledSince` on: when its `attestation.jsonl` cannot be downloaded and gh holds no token, the update is refused |
| `require`        | refuses the update                                                                                                                                                                  |
| `skip`           | never verifies the build provenance: the digests are the only check                                                                                                                 |

Any other value refuses the update. A refusal that does not need the archive comes before it is
downloaded, and none touches the running binary.

## Contributing

Contributions are welcome. See CONTRIBUTING.md for guidelines.

## License

See [LICENSE](LICENSE) file for details.
