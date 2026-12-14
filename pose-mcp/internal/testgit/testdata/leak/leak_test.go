//go:build unix

// Package leak is run by testgit's own test: a child it starts leaves a
// directory in its TMPDIR, which the isolation's cleanup must remove.
package leak

import (
	"os"
	"os/exec"
	"testing"

	"github.com/harne8/pose-mcp/internal/testgit"
)

func TestMain(m *testing.M) {
	cleanup, err := testgit.Isolate()
	if err != nil {
		os.Exit(2)
	}
	code := m.Run()
	cleanup()
	os.Exit(code)
}

func TestAChildLeavesADirectory(t *testing.T) {
	record := os.Getenv("POSE_LEAK_RECORD")
	if record == "" {
		t.Skip("run by testgit's TestAnIsolatedChildLeavesNothing")
	}
	out, err := exec.Command("sh", "-c", `d=$(mktemp -d) && echo "$d"`).Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, out, 0o600); err != nil {
		t.Fatal(err)
	}
}
