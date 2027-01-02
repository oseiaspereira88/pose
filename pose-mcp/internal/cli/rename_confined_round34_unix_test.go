//go:build linux || darwin

package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 34, relocation N162: a target folder that is a link is not
// followed by the one-step move: the file stays and nothing reaches the
// link's target.
func TestAOneStepMoveDoesNotFollowALinkedFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// The link stays inside the project: confinement to the root alone
	// would follow it.
	outside := filepath.Join(dir, "inner")
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "spec.md"), []byte("spec\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("inner", filepath.Join(dir, "moved")); err != nil {
		t.Fatal(err)
	}
	project, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer project.Close()
	if handled, err := renameNoReplaceAtomic(project, "spec.md", "moved/spec.md"); handled && err == nil {
		t.Fatal("N162: the move followed a linked folder")
	}
	if _, err := os.Lstat(filepath.Join(dir, "spec.md")); err != nil {
		t.Fatalf("N162: the file moved: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(outside, "spec.md")); err == nil {
		t.Fatal("N162: the file reached the link's target")
	}
}
