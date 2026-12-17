package selfupdate

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	// gitHubCLIName is the GitHub CLI's command.
	gitHubCLIName = "gh"
	// gitHubCLIHost pins every gh run to github.com, whatever host GH_HOST names.
	gitHubCLIHost = "GH_HOST=github.com"
	// gitHubCLIQueryTimeout bounds the gh runs that only ask gh about itself.
	gitHubCLIQueryTimeout = 30 * time.Second
)

// gitHubCLIVerifyFlags are the flags of gh attestation verify an update passes,
// which gh 2.51.0 and later have. From 2.51.0 on, gh also verifies a --bundle
// without being logged in.
func gitHubCLIVerifyFlags() []string {
	return []string{"--bundle", "--signer-workflow", "--deny-self-hosted-runners"}
}

// findGitHubCLI locates gh on the PATH.
func findGitHubCLI() (string, error) {
	return exec.LookPath(gitHubCLIName)
}

// runGitHubCLI runs the gh at path with args, its standard output and error
// written to output and its standard input empty, in this process's environment
// plus gitHubCLIEnv.
func (it *Command) runGitHubCLI(ctx context.Context, path string, output io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = append(os.Environ(), it.gitHubCLIEnv...)
	cmd.Stdout = output
	cmd.Stderr = output
	return cmd.Run()
}

// verifyingGitHubCLI returns the gh that verifies the build provenance, or, when
// none can, the reason.
func (it *Command) verifyingGitHubCLI() (string, string) {
	path, err := it.gitHubCLI()
	if err != nil {
		return "", "the GitHub CLI (gh) is not installed"
	}

	ctx, cancel := context.WithTimeout(context.Background(), gitHubCLIQueryTimeout)
	defer cancel()
	var usage bytes.Buffer
	err = it.runGitHubCLI(ctx, path, &usage, "attestation", "verify", "--help")
	for _, flag := range gitHubCLIVerifyFlags() {
		if err != nil || !strings.Contains(usage.String(), flag) {
			return "", fmt.Sprintf("gh %s cannot verify it, gh 2.51.0 or later can", it.gitHubCLIVersion(path))
		}
	}
	return path, ""
}

// gitHubCLIVersion is the version of the gh at path, or "unknown".
func (it *Command) gitHubCLIVersion(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), gitHubCLIQueryTimeout)
	defer cancel()
	var version bytes.Buffer
	if err := it.runGitHubCLI(ctx, path, &version, "--version"); err != nil {
		return "unknown"
	}
	// "gh version 2.107.0 (2026-12-10)"
	fields := strings.Fields(version.String())
	const versionField = 2
	if len(fields) <= versionField || fields[0] != gitHubCLIName || fields[1] != "version" {
		return "unknown"
	}
	return fields[versionField]
}

// gitHubCLIHasToken reports whether the gh at path holds a token for github.com,
// from GH_TOKEN, GITHUB_TOKEN or a login; the token gh prints is discarded.
// Without one, gh would fetch the attestation anonymously, from the 60 requests an
// hour GitHub allows an address, which the release lookup draws on too, and a
// lookup refused for that limit fails gh attestation verify as a forged archive
// does: the update would be refused for a reason that has nothing to do with it.
func (it *Command) gitHubCLIHasToken(path string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), gitHubCLIQueryTimeout)
	defer cancel()
	return it.runGitHubCLI(ctx, path, io.Discard, "auth", "token", "--hostname", "github.com") == nil
}
