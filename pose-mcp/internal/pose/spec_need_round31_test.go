package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Batch round 31, Q13: a flat status.md is a spec, read by its frontmatter;
// only a split directory's STATUS.md is a status file.
func TestAFlatStatusSpecIsReadByItsFrontmatter(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) ([]byte, error) {
		return exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).Output()
	}
	if _, err := git("init", "-q"); err != nil {
		t.Fatal(err)
	}
	write := func(rel, text string) {
		os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755)
		os.WriteFile(filepath.Join(root, rel), []byte(text), 0o644)
	}
	write(".pose/specs/status.md", "---\nslug: status\nstatus: in-progress\n---\n\nThe work is not done yet.\n")
	write(".pose/specs/2026-01-01-gamma/STATUS.md", "done\n")
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	write("x", "x")
	git("add", "-A")
	git("commit", "-q", "-m", "child")
	head, _ := git("rev-parse", "HEAD")
	commit := string(head[:len(head)-1])
	s := Store{Root: root}
	if done, err := specDoneAtParent(s.Root, git, commit, "status", ""); err != nil || done {
		t.Fatalf("Q13: a flat status.md in progress was judged closed: %v %v", done, err)
	}
	if done, err := specDoneAtParent(s.Root, git, commit, "gamma", ""); err != nil || !done {
		t.Fatalf("Q13: a split directory's STATUS.md is no longer read: %v %v", done, err)
	}
}

// Batch round 31, Q11: a measurement lists the spec catalogue once, not
// once more for every owner whose body it reads.
func TestSpecNeedListsTheCatalogueOnce(t *testing.T) {
	root, _ := specNeedRepo(t)
	listings := 0
	previous := specCatalogueListed
	specCatalogueListed = func(string) { listings++ }
	t.Cleanup(func() { specCatalogueListed = previous })
	if _, err := Needs(Store{Root: root}).SpecNeedFor("paths", []string{"lib/a.go", "lib/shared.go"}); err != nil {
		t.Fatal(err)
	}
	if listings > 1 {
		t.Fatalf("Q11: the catalogue was listed %d times for one measurement", listings)
	}
}

// Batch round 32, N11: reading each owner's body does not scan the whole
// memoized catalogue again per owner.
func TestSpecNeedScansTheCatalogueOnce(t *testing.T) {
	root, _ := specNeedRepo(t)
	scanned, scans := 0, 0
	previous := specSnapshotServed
	specSnapshotServed = func(n int) { scanned += n; scans++ }
	t.Cleanup(func() { specSnapshotServed = previous })
	if _, err := Needs(Store{Root: root}).SpecNeedFor("paths", []string{"lib/a.go"}); err != nil {
		t.Fatal(err)
	}
	if scans > 2 {
		t.Fatalf("N11: the catalogue was scanned %d times (%d specs copied) for one measurement", scans, scanned)
	}
}
