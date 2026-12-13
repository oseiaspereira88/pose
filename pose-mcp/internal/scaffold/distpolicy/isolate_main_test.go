package distpolicy

import (
	"fmt"
	"os"
	"testing"

	"github.com/harne8/pose-mcp/internal/testgit"
)

// TestMain gives the suite a private TMPDIR and Git configuration: its tests
// start processes or drive the engine, and nothing they create may outlive
// the suite (batch round 34, reclaims C9).
func TestMain(m *testing.M) {
	cleanup, err := testgit.Isolate()
	if err != nil {
		fmt.Fprintln(os.Stderr, "testgit.Isolate:", err)
		os.Exit(1)
	}
	code := m.Run()
	cleanup()
	os.Exit(code)
}
