package selfupdate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	logger "github.com/sirupsen/logrus"
)

const (
	// attestationBundleAssetName is the file a release publishes the attestation of
	// its archives in: the Sigstore bundle gh verifies them with, with no token and
	// no request to the GitHub API.
	attestationBundleAssetName = "attestation.jsonl"
	// maxAttestationBundleSize bounds the attestation.jsonl read into memory. It
	// holds one Sigstore bundle, a few kilobytes.
	maxAttestationBundleSize = 1 << 20
	// attestationModeSuffix ends the environment variable that sets the attestation
	// mode, after the binary's name: AUTOBUMP_ATTESTATION for autobump.
	attestationModeSuffix = "_ATTESTATION"
	// attestationVerifyTimeout bounds gh attestation verify, which may refresh the
	// Sigstore trust root and fetch the attestation from the GitHub API.
	attestationVerifyTimeout = 2 * time.Minute
	// maxGitHubCLIOutput bounds the output of a failed gh attestation verify an
	// error carries.
	maxGitHubCLIOutput = 4 << 10
)

// AttestationPolicy states how the releases of a tool are attested, so an update
// can verify the build provenance of the archive it downloads: that
// SignerWorkflow built it from the tool's repository on a GitHub-hosted runner.
type AttestationPolicy struct {
	// SignerWorkflow is the workflow that builds and attests every release, as gh
	// attestation verify --signer-workflow takes it:
	// "<owner>/<repo>/.github/workflows/<file>".
	SignerWorkflow string
	// BundledSince is the first release that publishes its attestation as
	// attestation.jsonl beside its archives, or empty when none is known to. When
	// that file cannot be downloaded from a release this one or later and gh holds
	// no token to fetch the attestation from the GitHub API instead, the update is
	// refused even in attestation mode auto: a release that should carry its
	// attestation and does not is never installed on its digests alone.
	BundledSince string
}

// WithAttestation makes every update verify the build provenance of the archive
// it downloads, as policy states it, and returns the command. Adopt it once the
// releases are attested: an update only installs a release newer than the
// running binary, so every release it can install then carries an attestation.
//
// The archive is verified by gh, the GitHub CLI (2.51.0 or later): gh
// attestation verify reads the attestation from the release's attestation.jsonl,
// or else, when gh holds a token for github.com, fetches it from the GitHub API.
// An archive gh does not verify is never installed. The environment variable
// <BINARY>_ATTESTATION (AUTOBUMP_ATTESTATION for autobump, the variable its
// install.sh reads too) sets what happens when gh cannot verify it: auto, the
// default, warns and relies on the release's digests alone, except for a release
// from BundledSince on, which it refuses; require refuses every such update; skip
// never verifies the build provenance.
func (it *Command) WithAttestation(policy AttestationPolicy) *Command {
	it.attestation = &policy
	return it
}

// attestationMode is what an update does when gh cannot verify the build
// provenance of the archive it downloads.
type attestationMode string

const (
	// attestationAuto verifies whenever gh can, and otherwise warns and relies on
	// the release's digests alone.
	attestationAuto attestationMode = "auto"
	// attestationRequire refuses every update whose build provenance gh cannot
	// verify.
	attestationRequire attestationMode = "require"
	// attestationSkip never verifies the build provenance.
	attestationSkip attestationMode = "skip"
)

// attestationModes maps each value of the mode variable to its mode; unset means
// auto.
func attestationModes() map[string]attestationMode {
	return map[string]attestationMode{
		"":                         attestationAuto,
		string(attestationAuto):    attestationAuto,
		string(attestationRequire): attestationRequire,
		string(attestationSkip):    attestationSkip,
	}
}

// attestationPlan is how an update verifies the build provenance of its archive.
type attestationPlan struct {
	// gitHubCLI is the gh that verifies it, empty when it is not verified.
	gitHubCLI string
	// bundle is the release's attestation.jsonl, saved beside the download, or
	// empty when gh fetches the attestation from the GitHub API.
	bundle string
}

// attestationModeVariable is the environment variable that sets the attestation
// mode of binaryName: the name in upper case, with "_" for every character a
// variable name cannot hold, then "_ATTESTATION".
func attestationModeVariable(binaryName string) string {
	name := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		default:
			return '_'
		}
	}, binaryName)
	return name + attestationModeSuffix
}

// attestationMode reads the attestation mode from the environment, failing on a
// value it does not know rather than guessing what was meant.
func (it *Command) attestationMode() (attestationMode, error) {
	variable := attestationModeVariable(it.binaryName)
	value := it.getenv(variable)
	mode, ok := attestationModes()[value]
	if !ok {
		return "", fmt.Errorf("unknown attestation mode %q in %s: it is auto, require or skip", value, variable)
	}
	return mode, nil
}

// planAttestation decides, before the archive is downloaded, whether and how its
// build provenance is verified: with the release's attestation.jsonl, which it
// saves in dir, or through the GitHub API. It fails when the update has to be
// refused without downloading anything.
func (it *Command) planAttestation(asset releaseAsset, dir string) (attestationPlan, error) {
	if it.attestation == nil {
		return attestationPlan{}, nil
	}
	if it.attestation.SignerWorkflow == "" {
		return attestationPlan{}, errors.New("its attestation policy names no signer workflow")
	}
	mode, err := it.attestationMode()
	if err != nil {
		return attestationPlan{}, err
	}
	if mode == attestationSkip {
		logger.Warnf(
			"Not verifying the build provenance (attestation mode %s): the release's digests are the only check",
			attestationSkip,
		)
		return attestationPlan{}, nil
	}

	gitHubCLI, reason := it.verifyingGitHubCLI()
	if reason != "" {
		return giveUpAttestation(mode, reason)
	}

	bundle, err := it.downloadAttestationBundle(asset, dir)
	if err != nil {
		return attestationPlan{}, err
	}
	if bundle != "" {
		return attestationPlan{gitHubCLI: gitHubCLI, bundle: bundle}, nil
	}

	if it.gitHubCLIHasToken(gitHubCLI) {
		logger.Infof("No %s could be downloaded from release %s, so gh fetches its attestation from the GitHub API",
			attestationBundleAssetName, asset.version)
		return attestationPlan{gitHubCLI: gitHubCLI}, nil
	}

	reason = fmt.Sprintf("no %s could be downloaded from release %s, and gh holds no token for github.com "+
		"to fetch its attestation from the GitHub API", attestationBundleAssetName, asset.version)
	if it.isBundled(asset.version) {
		return attestationPlan{}, fmt.Errorf("%s, though every release from %s on publishes one: try again, "+
			"run gh auth login or set GH_TOKEN so gh verifies it through the API, or set %s=%s to update on "+
			"the release's digests alone", reason, it.attestation.BundledSince,
			attestationModeVariable(it.binaryName), attestationSkip)
	}
	return giveUpAttestation(mode, reason+": run gh auth login, or set GH_TOKEN")
}

// giveUpAttestation gives up verifying the build provenance, for reason: mode
// require refuses the update, and auto warns and relies on the release's digests.
func giveUpAttestation(mode attestationMode, reason string) (attestationPlan, error) {
	if mode == attestationRequire {
		return attestationPlan{}, fmt.Errorf("cannot verify its build provenance, which attestation mode %s needs: %s",
			attestationRequire, reason)
	}
	logger.Warnf("Not verifying the build provenance: %s. The release's digests are the only check.", reason)
	return attestationPlan{}, nil
}

// isBundled reports whether release version is one the policy expects to publish
// its attestation.jsonl.
func (it *Command) isBundled(version string) bool {
	since := strings.TrimPrefix(it.attestation.BundledSince, "v")
	return since != "" && CompareVersions(version, since) >= 0
}

// downloadAttestationBundle saves the release's attestation.jsonl in dir and
// returns its path, or returns "" when the release lists none or it cannot be
// downloaded.
func (it *Command) downloadAttestationBundle(asset releaseAsset, dir string) (string, error) {
	if asset.bundleURL == "" {
		return "", nil
	}
	bundle, err := fetchReleaseFile(asset.bundleURL, attestationBundleAssetName, maxAttestationBundleSize)
	if err != nil {
		logger.Warnf("Could not download the release's %s: %v", attestationBundleAssetName, err)
		return "", nil
	}
	if len(bundle) == 0 {
		logger.Warnf("The release's %s is empty", attestationBundleAssetName)
		return "", nil
	}

	// gh tells a bundle file's format by its extension, so it keeps the release's name
	path := filepath.Join(dir, attestationBundleAssetName)
	if err = os.WriteFile(path, bundle, 0o600); err != nil {
		return "", fmt.Errorf("failed to save %s: %w", attestationBundleAssetName, err)
	}
	return path, nil
}

// verifyAttestation runs gh attestation verify on the downloaded archive as plan
// says, and fails unless gh proves that the policy's signer workflow built it
// from this repository on a GitHub-hosted runner: gh checks the attestation's
// signature, the identity that signed it and that it names the archive's SHA-256.
func (it *Command) verifyAttestation(plan attestationPlan, archive string, asset releaseAsset) error {
	if plan.gitHubCLI == "" {
		return nil
	}

	args := []string{"attestation", "verify", archive}
	if plan.bundle != "" {
		logger.Infof("Verifying the build provenance with the release's %s...", attestationBundleAssetName)
		args = append(args, "--bundle", plan.bundle)
	} else {
		logger.Info("Verifying the build provenance through the GitHub API...")
	}
	args = append(args,
		"--repo", it.owner+"/"+it.repo,
		"--signer-workflow", it.attestation.SignerWorkflow,
		"--deny-self-hosted-runners",
	)

	ctx, cancel := context.WithTimeout(context.Background(), attestationVerifyTimeout)
	defer cancel()
	var output bytes.Buffer
	if err := it.runGitHubCLI(ctx, plan.gitHubCLI, &output, args...); err != nil {
		return fmt.Errorf("gh could not verify its build provenance (%w):\n%s", err, truncated(output.String()))
	}

	logger.Infof("Build provenance verified: %s built %s from %s/%s",
		it.attestation.SignerWorkflow, asset.name, it.owner, it.repo)
	return nil
}

// truncated is text without its surrounding blank space, cut to
// maxGitHubCLIOutput bytes.
func truncated(text string) string {
	text = strings.TrimSpace(text)
	if len(text) > maxGitHubCLIOutput {
		return text[:maxGitHubCLIOutput] + "..."
	}
	return text
}
