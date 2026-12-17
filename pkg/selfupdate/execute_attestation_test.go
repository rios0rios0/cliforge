package selfupdate_test

import (
	"net/http"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/cliforge/pkg/selfupdate"
)

const (
	// signerWorkflow is the workflow the fixture releases are attested by.
	signerWorkflow = "acme/pipelines/.github/workflows/go-binary.yaml"
	// fixtureBundle stands in for the attestation.jsonl a release publishes: the
	// fake gh hands it back and never parses it.
	fixtureBundle = "fixture-bundle-placeholder\n"
	// oldGitHubCLIUsage is gh attestation verify --help from a gh older than
	// 2.51.0, which lacks --deny-self-hosted-runners.
	oldGitHubCLIUsage = `Flags:
  -b, --bundle string                  Path to bundle on disk
  -R, --repo string                    Repository name in the format <owner>/<repo>
      --signer-workflow string         Enforce that the attestations were signed by the given workflow
`
)

// attestedCommandFor builds a command that updates binary from server and
// verifies the build provenance as policy states it. Unless opts say otherwise it
// finds no gh and reads an empty environment, so neither the gh nor the
// variables of the machine running the test take part.
func attestedCommandFor(
	server *releaseServer, binary string, policy selfupdate.AttestationPolicy, opts ...selfupdate.TestOption,
) *selfupdate.Command {
	defaults := []selfupdate.TestOption{
		selfupdate.WithAPIBaseURL(server.URL),
		selfupdate.WithExecutable(binary),
		selfupdate.WithoutGitHubCLI(),
		selfupdate.WithEnvironment(nil),
	}
	return selfupdate.NewTestCommand(owner, repo, binaryName, currentVersion, append(defaults, opts...)...).
		WithAttestation(policy)
}

// attestationMode sets the attestation mode of binaryName to mode.
func attestationMode(mode string) selfupdate.TestOption {
	return selfupdate.WithEnvironment(map[string]string{selfupdate.AttestationModeVariable(binaryName): mode})
}

// attestedRelease is the latest release, whose archive holds "new release", with
// the fixture attestation.jsonl beside it.
func attestedRelease(t *testing.T) release {
	t.Helper()
	return release{
		version: latestVersion,
		archive: releaseArchive(t, binaryFileName(), "new release"),
		bundle:  []byte(fixtureBundle),
	}
}

// flagValue is the value args give flag, or "" when they do not give it.
func flagValue(args []string, flag string) string {
	i := slices.Index(args, flag)
	if i < 0 || i+1 >= len(args) {
		return ""
	}
	return args[i+1]
}

func TestExecuteVerifiesTheBuildProvenance(t *testing.T) {
	t.Parallel()

	policy := selfupdate.AttestationPolicy{SignerWorkflow: signerWorkflow}
	assetName := selfupdate.ReleaseAssetName(binaryName, latestVersion)

	t.Run("should install the release when gh verifies it with its attestation.jsonl", func(t *testing.T) {
		t.Parallel()
		// given -- gh holds no token, which a bundle does not need
		binary := installedBinary(t, "old release")
		rel := attestedRelease(t)
		server := newReleaseServer(t, rel)
		gh := newFakeGitHubCLI(t, fakeGitHubCLIScript{})

		// when
		err := attestedCommandFor(server, binary, policy, gh.option()).Execute(false, true)

		// then
		require.NoError(t, err)
		assert.Equal(t, "new release", readFile(t, binary))
		require.Equal(t, []string{"attestation verify --help", "attestation verify"}, gh.commands())
		verify := gh.calls()[1]
		assert.Equal(t, sha256Hex(rel.archive), verify.ArchiveSHA256)
		assert.Equal(t, fixtureBundle, verify.Bundle)
		assert.Equal(t, "attestation.jsonl", filepath.Base(flagValue(verify.Args, "--bundle")))
		assert.Equal(t, owner+"/"+repo, flagValue(verify.Args, "--repo"))
		assert.Equal(t, signerWorkflow, flagValue(verify.Args, "--signer-workflow"))
		assert.Contains(t, verify.Args, "--deny-self-hosted-runners")
		assert.Equal(t, "github.com", verify.Host)
	})

	t.Run(
		"should verify through the API when no attestation.jsonl is published and gh holds a token",
		func(t *testing.T) {
			t.Parallel()
			// given
			binary := installedBinary(t, "old release")
			rel := attestedRelease(t)
			rel.bundle = nil
			server := newReleaseServer(t, rel)
			gh := newFakeGitHubCLI(t, fakeGitHubCLIScript{Token: true})

			// when
			err := attestedCommandFor(server, binary, policy, gh.option()).Execute(false, true)

			// then
			require.NoError(t, err)
			assert.Equal(t, "new release", readFile(t, binary))
			require.Equal(t, []string{"attestation verify --help", "auth token", "attestation verify"}, gh.commands())
			verify := gh.calls()[2]
			assert.NotContains(t, verify.Args, "--bundle")
			assert.Equal(t, sha256Hex(rel.archive), verify.ArchiveSHA256)
			assert.Equal(t, signerWorkflow, flagValue(verify.Args, "--signer-workflow"))
			assert.Zero(t, server.bundleFetches.Load())
		},
	)

	t.Run(
		"should fall back to the API when attestation.jsonl fails to download and gh holds a token",
		func(t *testing.T) {
			t.Parallel()
			// given
			binary := installedBinary(t, "old release")
			rel := attestedRelease(t)
			rel.bundleStatus = http.StatusNotFound
			server := newReleaseServer(t, rel)
			gh := newFakeGitHubCLI(t, fakeGitHubCLIScript{Token: true})

			// when
			err := attestedCommandFor(server, binary, policy, gh.option()).Execute(false, true)

			// then
			require.NoError(t, err)
			assert.Equal(t, "new release", readFile(t, binary))
			assert.Equal(t, int32(1), server.bundleFetches.Load())
			require.Equal(t, []string{"attestation verify --help", "auth token", "attestation verify"}, gh.commands())
			assert.NotContains(t, gh.calls()[2].Args, "--bundle")
		},
	)

	t.Run("should fall back to the API when attestation.jsonl is empty and gh holds a token", func(t *testing.T) {
		t.Parallel()
		// given
		binary := installedBinary(t, "old release")
		rel := attestedRelease(t)
		rel.bundle = []byte{}
		server := newReleaseServer(t, rel)
		gh := newFakeGitHubCLI(t, fakeGitHubCLIScript{Token: true})

		// when
		err := attestedCommandFor(server, binary, policy, gh.option()).Execute(false, true)

		// then
		require.NoError(t, err)
		assert.Equal(t, "new release", readFile(t, binary))
		require.Equal(t, []string{"attestation verify --help", "auth token", "attestation verify"}, gh.commands())
		assert.NotContains(t, gh.calls()[2].Args, "--bundle")
	})

	t.Run("should refuse the release when gh does not verify its build provenance", func(t *testing.T) {
		t.Parallel()
		// given
		binary := installedBinary(t, "old release")
		server := newReleaseServer(t, attestedRelease(t))
		gh := newFakeGitHubCLI(t, fakeGitHubCLIScript{
			VerifyOutput: "fixture: no attestation names the signer workflow\n",
			VerifyExit:   1,
		})

		// when
		err := attestedCommandFor(server, binary, policy, gh.option()).Execute(false, true)

		// then
		require.ErrorContains(t, err, "refusing to install "+assetName)
		require.ErrorContains(t, err, "gh could not verify its build provenance")
		require.ErrorContains(t, err, "fixture: no attestation names the signer workflow")
		assertUntouched(t, binary)
	})
}

func TestExecuteWithoutAVerifiableBuildProvenance(t *testing.T) {
	t.Parallel()

	policy := selfupdate.AttestationPolicy{SignerWorkflow: signerWorkflow}
	bundledSince := func(version string) selfupdate.AttestationPolicy {
		return selfupdate.AttestationPolicy{SignerWorkflow: signerWorkflow, BundledSince: version}
	}
	assetName := selfupdate.ReleaseAssetName(binaryName, latestVersion)

	t.Run(
		"should refuse a release from BundledSince on without downloading it when gh has no token",
		func(t *testing.T) {
			t.Parallel()
			// given
			binary := installedBinary(t, "old release")
			rel := attestedRelease(t)
			rel.bundle = nil
			server := newReleaseServer(t, rel)
			gh := newFakeGitHubCLI(t, fakeGitHubCLIScript{})

			// when
			err := attestedCommandFor(server, binary, bundledSince(latestVersion), gh.option()).Execute(false, true)

			// then
			require.ErrorContains(t, err, "refusing to install "+assetName)
			require.ErrorContains(t, err, "though every release from "+latestVersion+" on publishes one")
			require.ErrorContains(t, err, "TOOL_ATTESTATION=skip")
			assert.Equal(t, []string{"attestation verify --help", "auth token"}, gh.commands())
			assert.Zero(t, server.downloads.Load())
			assertUntouched(t, binary)
		},
	)

	t.Run("should refuse a release from BundledSince on whose attestation.jsonl fails to download", func(t *testing.T) {
		t.Parallel()
		// given
		binary := installedBinary(t, "old release")
		rel := attestedRelease(t)
		rel.bundleStatus = http.StatusInternalServerError
		server := newReleaseServer(t, rel)
		gh := newFakeGitHubCLI(t, fakeGitHubCLIScript{})

		// when
		err := attestedCommandFor(server, binary, bundledSince(latestVersion), gh.option()).Execute(false, true)

		// then
		require.ErrorContains(t, err, "though every release from "+latestVersion+" on publishes one")
		assert.Equal(t, int32(1), server.bundleFetches.Load())
		assert.Zero(t, server.downloads.Load())
		assertUntouched(t, binary)
	})

	t.Run("should read BundledSince written with a leading v", func(t *testing.T) {
		t.Parallel()
		// given
		binary := installedBinary(t, "old release")
		rel := attestedRelease(t)
		rel.bundle = nil
		server := newReleaseServer(t, rel)
		gh := newFakeGitHubCLI(t, fakeGitHubCLIScript{})

		// when
		err := attestedCommandFor(server, binary, bundledSince("v"+latestVersion), gh.option()).Execute(false, true)

		// then
		require.ErrorContains(t, err, "though every release from v"+latestVersion+" on publishes one")
		assert.Zero(t, server.downloads.Load())
		assertUntouched(t, binary)
	})

	t.Run("should install a release before BundledSince on its digests alone when gh has no token", func(t *testing.T) {
		t.Parallel()
		// given
		binary := installedBinary(t, "old release")
		rel := attestedRelease(t)
		rel.bundle = nil
		server := newReleaseServer(t, rel)
		gh := newFakeGitHubCLI(t, fakeGitHubCLIScript{})

		// when
		err := attestedCommandFor(server, binary, bundledSince("1.2.0"), gh.option()).Execute(false, true)

		// then
		require.NoError(t, err)
		assert.Equal(t, "new release", readFile(t, binary))
		assert.Equal(t, []string{"attestation verify --help", "auth token"}, gh.commands())
	})

	t.Run("should refuse the release without downloading it in mode require when gh has no token", func(t *testing.T) {
		t.Parallel()
		// given
		binary := installedBinary(t, "old release")
		rel := attestedRelease(t)
		rel.bundle = nil
		server := newReleaseServer(t, rel)
		gh := newFakeGitHubCLI(t, fakeGitHubCLIScript{})

		// when
		err := attestedCommandFor(server, binary, policy, gh.option(), attestationMode("require")).
			Execute(false, true)

		// then
		require.ErrorContains(t, err, "refusing to install "+assetName)
		require.ErrorContains(t, err, "which attestation mode require needs")
		require.ErrorContains(t, err, "gh holds no token for github.com")
		assert.Zero(t, server.downloads.Load())
		assertUntouched(t, binary)
	})

	t.Run("should install the release on its digests alone in mode auto when gh is not installed", func(t *testing.T) {
		t.Parallel()
		// given
		binary := installedBinary(t, "old release")
		server := newReleaseServer(t, attestedRelease(t))

		// when
		err := attestedCommandFor(server, binary, policy).Execute(false, true)

		// then
		require.NoError(t, err)
		assert.Equal(t, "new release", readFile(t, binary))
		assert.Zero(t, server.bundleFetches.Load())
	})

	t.Run(
		"should refuse the release without downloading it in mode require when gh is not installed",
		func(t *testing.T) {
			t.Parallel()
			// given
			binary := installedBinary(t, "old release")
			server := newReleaseServer(t, attestedRelease(t))

			// when
			err := attestedCommandFor(server, binary, policy, attestationMode("require")).Execute(false, true)

			// then
			require.ErrorContains(t, err, "the GitHub CLI (gh) is not installed")
			assert.Zero(t, server.downloads.Load())
			assertUntouched(t, binary)
		},
	)

	t.Run("should install the release on its digests alone in mode auto when gh is too old", func(t *testing.T) {
		t.Parallel()
		// given
		binary := installedBinary(t, "old release")
		server := newReleaseServer(t, attestedRelease(t))
		gh := newFakeGitHubCLI(t, fakeGitHubCLIScript{Version: "2.50.0", Usage: oldGitHubCLIUsage, Token: true})

		// when
		err := attestedCommandFor(server, binary, policy, gh.option()).Execute(false, true)

		// then
		require.NoError(t, err)
		assert.Equal(t, "new release", readFile(t, binary))
		assert.Equal(t, []string{"attestation verify --help", "--version"}, gh.commands())
		assert.Zero(t, server.bundleFetches.Load())
	})

	t.Run("should refuse the release in mode require when gh is too old to verify it", func(t *testing.T) {
		t.Parallel()
		// given
		binary := installedBinary(t, "old release")
		server := newReleaseServer(t, attestedRelease(t))
		gh := newFakeGitHubCLI(t, fakeGitHubCLIScript{Version: "2.50.0", Usage: oldGitHubCLIUsage, Token: true})

		// when
		err := attestedCommandFor(server, binary, policy, gh.option(), attestationMode("require")).
			Execute(false, true)

		// then
		require.ErrorContains(t, err, "gh 2.50.0 cannot verify it, gh 2.51.0 or later can")
		assert.Zero(t, server.downloads.Load())
		assertUntouched(t, binary)
	})

	t.Run("should neither run gh nor fetch attestation.jsonl in mode skip", func(t *testing.T) {
		t.Parallel()
		// given
		binary := installedBinary(t, "old release")
		server := newReleaseServer(t, attestedRelease(t))
		gh := newFakeGitHubCLI(t, fakeGitHubCLIScript{Token: true})

		// when
		err := attestedCommandFor(server, binary, bundledSince(latestVersion), gh.option(), attestationMode("skip")).
			Execute(false, true)

		// then
		require.NoError(t, err)
		assert.Equal(t, "new release", readFile(t, binary))
		assert.Empty(t, gh.calls())
		assert.Zero(t, server.bundleFetches.Load())
	})

	t.Run("should refuse the update without downloading it when the mode is unknown", func(t *testing.T) {
		t.Parallel()
		// given
		binary := installedBinary(t, "old release")
		server := newReleaseServer(t, attestedRelease(t))
		gh := newFakeGitHubCLI(t, fakeGitHubCLIScript{Token: true})

		// when
		err := attestedCommandFor(server, binary, policy, gh.option(), attestationMode("strict")).
			Execute(false, true)

		// then
		require.ErrorContains(t, err, `unknown attestation mode "strict" in TOOL_ATTESTATION`)
		assert.Empty(t, gh.calls())
		assert.Zero(t, server.downloads.Load())
		assertUntouched(t, binary)
	})

	t.Run("should refuse the update when its attestation policy names no signer workflow", func(t *testing.T) {
		t.Parallel()
		// given
		binary := installedBinary(t, "old release")
		server := newReleaseServer(t, attestedRelease(t))
		gh := newFakeGitHubCLI(t, fakeGitHubCLIScript{Token: true})

		// when
		err := attestedCommandFor(server, binary, selfupdate.AttestationPolicy{}, gh.option()).Execute(false, true)

		// then
		require.ErrorContains(t, err, "its attestation policy names no signer workflow")
		assert.Empty(t, gh.calls())
		assert.Zero(t, server.downloads.Load())
		assertUntouched(t, binary)
	})

	t.Run("should never run gh without an attestation policy", func(t *testing.T) {
		t.Parallel()
		// given
		binary := installedBinary(t, "old release")
		server := newReleaseServer(t, attestedRelease(t))
		gh := newFakeGitHubCLI(t, fakeGitHubCLIScript{Token: true})
		command := selfupdate.NewTestCommand(owner, repo, binaryName, currentVersion,
			selfupdate.WithAPIBaseURL(server.URL),
			selfupdate.WithExecutable(binary),
			gh.option(),
		)

		// when
		err := command.Execute(false, true)

		// then
		require.NoError(t, err)
		assert.Equal(t, "new release", readFile(t, binary))
		assert.Empty(t, gh.calls())
		assert.Zero(t, server.bundleFetches.Load())
	})
}

func TestAttestationModeVariable(t *testing.T) {
	t.Parallel()

	t.Run("should name the variable after the binary in upper case with underscores", func(t *testing.T) {
		t.Parallel()
		// given
		names := map[string]string{
			"autobump":    "AUTOBUMP_ATTESTATION",
			"dev-toolkit": "DEV_TOOLKIT_ATTESTATION",
			"code.guru2":  "CODE_GURU2_ATTESTATION",
		}

		for name, want := range names {
			// when
			variable := selfupdate.AttestationModeVariable(name)

			// then
			assert.Equal(t, want, variable, "binary %q", name)
		}
	})
}
