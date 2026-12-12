package cli

import (
	"bytes"
	"os"
	"os/exec"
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

// Batch round 20, IO-N5: when the worktree family's parent does not exist
// yet, it is made before Git runs, so a parent swapped while Git runs is
// still reported.
func TestAParentMadeForTheFirstWorktreeIsStillChecked(t *testing.T) {
	root := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(filepath.Join(root, ".pose", "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(root, ".pose", "specs", "2026-12-02-one.md"), []byte("---\nslug: one\nstatus: draft\ncreated_at: 2026-12-02\n---\n\n# Spec\n"), 0o644)
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-qm", "init"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	dir := specWorktreeDir(root, "one")
	if _, err := os.Lstat(filepath.Dir(dir)); !os.IsNotExist(err) {
		t.Skipf("the parent already exists: %v", err)
	}
	defer func() { betweenSpecWorktreeAddAndCheck = nil }()
	// The swap must run and succeed, so only the swap fails the command
	// (batch round 28, IO9WorktreeFixture).
	swapped := false
	betweenSpecWorktreeAddAndCheck = func(dir string) {
		parent := filepath.Dir(dir)
		if err := os.Rename(parent, parent+".moved"); err != nil {
			t.Errorf("the swap could not move the parent: %v", err)
			return
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Errorf("the swap could not make the replacement: %v", err)
			return
		}
		swapped = true
	}
	var out, errOut bytes.Buffer
	if code := cmdSpecsWorktree(root, []string{"one", "--apply"}, &out, &errOut); code == 0 || !swapped {
		t.Fatalf("IO-N5: a parent replaced while Git ran was not reported (swapped %v): %s%s", swapped, out.String(), errOut.String())
	}
	exec.Command("git", "-C", root, "worktree", "prune").Run()
}
