package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// Spec pose-instance-io-is-bound-to-the-checked-object R3/R4: git worktree add
// takes the destination by path, so the parent checked before it must still
// be the same directory once Git is done.
func TestASpecWorktreeWhoseParentWasSwappedIsReported(t *testing.T) {
	base := t.TempDir()
	parent := filepath.Join(base, "parent")
	dir := filepath.Join(parent, "wt")
	os.MkdirAll(dir, 0o755)
	before, err := os.Lstat(parent)
	if err != nil {
		t.Fatal(err)
	}
	if problem := specWorktreeLandedWhereChecked(dir, before); problem != "" {
		t.Fatalf("control: %s", problem)
	}
	defer func() { betweenSpecWorktreeAddAndCheck = nil }()
	betweenSpecWorktreeAddAndCheck = func(string) {
		os.Rename(parent, parent+".moved")
		os.MkdirAll(dir, 0o755)
	}
	if problem := specWorktreeLandedWhereChecked(dir, before); problem == "" {
		t.Fatal("R4: a parent replaced while Git ran was not reported")
	}
}
