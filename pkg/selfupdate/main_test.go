package selfupdate_test

import (
	"os"
	"testing"
	"time"
)

const (
	// runAsReleaseEnv makes this test binary stand in for a release that keeps
	// running: started with it set, the binary only waits to be killed.
	runAsReleaseEnv = "CLIFORGE_TEST_RUN_AS_RELEASE"
	// releaseLifetime bounds how long such a stand-in waits if nobody kills it.
	releaseLifetime = 2 * time.Minute
	// fakeGitHubCLIEnv makes this test binary stand in for gh: started with it
	// set to a script file, the binary answers as the script says and logs the
	// call beside it.
	fakeGitHubCLIEnv = "CLIFORGE_TEST_FAKE_GH"
)

func TestMain(m *testing.M) {
	if os.Getenv(runAsReleaseEnv) == "1" {
		time.Sleep(releaseLifetime)
		return
	}
	if script := os.Getenv(fakeGitHubCLIEnv); script != "" {
		os.Exit(runFakeGitHubCLI(script, os.Args[1:]))
	}
	os.Exit(m.Run())
}
