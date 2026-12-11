package worktreeruntime

import (
	"os"
	"testing"

	"github.com/harne8/pose-mcp/internal/testgit"
)

// TestMain isolates the git these tests start from the repository and the
// configuration of whoever runs the suite (spec
// test-git-ignores-an-inherited-repository; batch round 26,
// IsolationCoverage).
func TestMain(m *testing.M) {
	cleanup, err := testgit.Isolate()
	if err != nil {
		panic(err)
	}
	code := m.Run()
	cleanup()
	os.Exit(code)
}
