package selfupdate_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/cliforge/pkg/selfupdate"
)

// currentGitHubCLIUsage is the part of gh attestation verify --help an update
// reads, from a gh that has every flag it passes.
const currentGitHubCLIUsage = `Flags:
  -b, --bundle string                  Path to bundle on disk
      --deny-self-hosted-runners       Fail verification for attestations generated on self-hosted runners
  -R, --repo string                    Repository name in the format <owner>/<repo>
      --signer-workflow string         Enforce that the attestations were signed by the given workflow
`

// fakeGitHubCLIScript is what the fake gh answers.
type fakeGitHubCLIScript struct {
	// Version is the version gh --version prints; empty means 2.107.0.
	Version string `json:"version"`
	// Usage is what gh attestation verify --help prints; empty means
	// currentGitHubCLIUsage.
	Usage string `json:"usage"`
	// Token is whether gh auth token answers with a token for github.com.
	Token bool `json:"token"`
	// VerifyOutput and VerifyExit are what gh attestation verify prints and exits
	// with.
	VerifyOutput string `json:"verifyOutput"`
	VerifyExit   int    `json:"verifyExit"`
}

// fakeGitHubCLICall is one run of the fake gh.
type fakeGitHubCLICall struct {
	Args []string `json:"args"`
	// Host is the GH_HOST it ran with.
	Host string `json:"host"`
	// ArchiveSHA256 is the SHA-256 of the file gh attestation verify was given.
	ArchiveSHA256 string `json:"archiveSha256"`
	// Bundle is the content of the file passed as --bundle.
	Bundle string `json:"bundle"`
}

// command names the gh command of the call: "attestation verify", "auth token",
// or every argument for gh attestation verify --help and gh --version.
func (call fakeGitHubCLICall) command() string {
	if len(call.Args) < 2 || slices.Contains(call.Args, "--help") {
		return strings.Join(call.Args, " ")
	}
	return call.Args[0] + " " + call.Args[1]
}

// fakeGitHubCLI is this test binary standing in for the gh an update runs.
type fakeGitHubCLI struct {
	t      *testing.T
	script string
}

// newFakeGitHubCLI writes script for a fake gh of the test's own.
func newFakeGitHubCLI(t *testing.T, script fakeGitHubCLIScript) *fakeGitHubCLI {
	t.Helper()
	if script.Version == "" {
		script.Version = "2.107.0"
	}
	if script.Usage == "" {
		script.Usage = currentGitHubCLIUsage
	}
	path := filepath.Join(t.TempDir(), "gh-script.json")
	content, err := json.Marshal(script)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, content, 0o600))
	return &fakeGitHubCLI{t: t, script: path}
}

// option makes this fake the gh a command runs.
func (gh *fakeGitHubCLI) option() selfupdate.TestOption {
	gh.t.Helper()
	self, err := os.Executable()
	require.NoError(gh.t, err)
	return selfupdate.WithGitHubCLI(self, fakeGitHubCLIEnv+"="+gh.script)
}

// calls lists the runs of this fake, in order.
func (gh *fakeGitHubCLI) calls() []fakeGitHubCLICall {
	gh.t.Helper()
	content, err := os.ReadFile(gh.script + ".calls")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	require.NoError(gh.t, err)
	var calls []fakeGitHubCLICall
	for line := range strings.Lines(string(content)) {
		var call fakeGitHubCLICall
		require.NoError(gh.t, json.Unmarshal([]byte(line), &call))
		calls = append(calls, call)
	}
	return calls
}

// commands names the gh command of each run of this fake, in order.
func (gh *fakeGitHubCLI) commands() []string {
	gh.t.Helper()
	var commands []string
	for _, call := range gh.calls() {
		commands = append(commands, call.command())
	}
	return commands
}

// runFakeGitHubCLI answers args as the script at scriptPath says, after logging
// the call, and returns the exit status.
func runFakeGitHubCLI(scriptPath string, args []string) int {
	var script fakeGitHubCLIScript
	content, err := os.ReadFile(filepath.Clean(scriptPath))
	if err == nil {
		err = json.Unmarshal(content, &script)
	}
	if err == nil {
		err = logFakeGitHubCLICall(scriptPath+".calls", args)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}

	answers := map[string]func() int{
		"--version": func() int {
			fmt.Fprintf(os.Stdout, "gh version %s (2026-12-10)\nhttps://github.com/cli/cli/releases/tag/v%s\n",
				script.Version, script.Version)
			return 0
		},
		"attestation verify --help": func() int {
			fmt.Fprint(os.Stdout, script.Usage)
			return 0
		},
		"auth token --hostname github.com": func() int {
			if !script.Token {
				fmt.Fprintln(os.Stderr, "no oauth token found for github.com")
				return 1
			}
			fmt.Fprintln(os.Stdout, "fixture-token-placeholder")
			return 0
		},
	}
	if answer, ok := answers[strings.Join(args, " ")]; ok {
		return answer()
	}
	if len(args) > 2 && args[0] == "attestation" && args[1] == "verify" {
		fmt.Fprint(os.Stdout, script.VerifyOutput)
		return script.VerifyExit
	}
	fmt.Fprintf(os.Stderr, "unknown command %q\n", args)
	return 1
}

// logFakeGitHubCLICall appends the call with args to the log at path, with what
// it was given to verify.
func logFakeGitHubCLICall(path string, args []string) error {
	call := fakeGitHubCLICall{Args: args, Host: os.Getenv("GH_HOST")}
	if len(args) > 2 && args[0] == "attestation" && args[1] == "verify" && args[2] != "--help" {
		archive, err := os.ReadFile(filepath.Clean(args[2]))
		if err != nil {
			return err
		}
		sum := sha256.Sum256(archive)
		call.ArchiveSHA256 = hex.EncodeToString(sum[:])
	}
	if i := slices.Index(args, "--bundle"); i >= 0 && i+1 < len(args) {
		bundle, err := os.ReadFile(filepath.Clean(args[i+1]))
		if err != nil {
			return err
		}
		call.Bundle = string(bundle)
	}

	line, err := json.Marshal(call)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Clean(path), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(append(line, '\n'))
	return errors.Join(err, file.Close())
}
