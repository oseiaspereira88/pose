package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 31, N14: a second edit to a file the spec created keeps its
// created claim; only the claims the commit adds are read back.
func TestASecondEditKeepsTheCreatedClaim(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	specPath := filepath.Join(root, ".pose/specs/alpha.md")
	os.WriteFile(filepath.Join(root, "lib/new.go"), []byte("package lib\n"), 0o644)
	var code int
	var said string
	inDir(t, root, func() { code, said = runPose(t, root, "commit", "--spec", "alpha", "-m", "feat: new", "lib/new.go") })
	if code != 0 {
		t.Fatalf("first commit: %d %s", code, said)
	}
	os.WriteFile(filepath.Join(root, "lib/new.go"), []byte("package lib\n\nconst X = 1\n"), 0o644)
	inDir(t, root, func() { code, said = runPose(t, root, "commit", "--spec", "alpha", "-m", "fix: new", "lib/new.go") })
	after, _ := os.ReadFile(specPath)
	if code != 0 {
		t.Fatalf("N14: a second edit to a created file was refused: %d %s", code, said)
	}
	if !strings.Contains(string(after), "- created: lib/new.go\n") || strings.Contains(string(after), "modified: lib/new.go") {
		t.Fatalf("N14: the created claim changed: %q", after)
	}
	_ = git
}
