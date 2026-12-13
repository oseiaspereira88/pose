package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 33, N1503: where no one-step exclusive move exists, a file
// is not moved by linking and removing, which would delete a save made in
// between: the move is refused and both names are left as they were.
func TestAFileIsNotMovedWithoutAOneStepMove(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.md"), []byte("source\n"), 0o644)
	project, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer project.Close()
	old := oneStepRename
	oneStepRename = func(*os.Root, string, string) (bool, error) { return false, nil }
	defer func() { oneStepRename = old }()
	if err := renameNoReplace(project, "a.md", "b.md"); err == nil {
		t.Fatal("N1503: a file was moved without a one-step exclusive move")
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "a.md")); string(raw) != "source\n" {
		t.Fatalf("N1503: the source changed: %q", raw)
	}
	if _, err := os.Lstat(filepath.Join(dir, "b.md")); err == nil {
		t.Fatal("N1503: a destination was made")
	}
}
