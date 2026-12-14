//go:build unix

package testgit

import (
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 39, reclaims Z7: the guard's accepted lifecycle is exercised
// with a real child: a package that isolates as the guard requires runs a
// child that leaves a directory in its TMPDIR, and once the package's
// tests end nothing of it is left, inside or outside the isolation.
func TestAnIsolatedChildLeavesNothing(t *testing.T) {
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("the go tool is not on PATH")
	}
	fixture := filepath.Join("testdata", "leak", "leak_test.go")
	file, err := parser.ParseFile(token.NewFileSet(), fixture, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	if starts, isolates := gitUseOf(file); !starts || !isolates {
		t.Fatalf("Z7: the guard does not accept the fixture it exercises: starts %v isolates %v", starts, isolates)
	}
	outer := t.TempDir()
	record := filepath.Join(t.TempDir(), "leaked")
	cmd := exec.Command(goTool, "test", "-count=1", "./testdata/leak")
	cmd.Env = append(os.Environ(), "POSE_LEAK_RECORD="+record, "TMPDIR="+outer)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Z7: the fixture failed: %v %s", err, out)
	}
	raw, err := os.ReadFile(record)
	if err != nil {
		t.Fatalf("Z7: the fixture's child did not run: %v", err)
	}
	leaked := strings.TrimSpace(string(raw))
	if !strings.Contains(leaked, "pose-testgit-") {
		t.Fatalf("Z7: the child's TMPDIR was not the isolated one: %s", leaked)
	}
	if _, err := os.Lstat(leaked); !os.IsNotExist(err) {
		t.Fatalf("Z7: the child's directory outlived the isolation: %v", err)
	}
	entries, _ := os.ReadDir(outer)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "pose-testgit-") {
			t.Fatalf("Z7: the isolation itself was left in TMPDIR: %s", e.Name())
		}
	}
}
