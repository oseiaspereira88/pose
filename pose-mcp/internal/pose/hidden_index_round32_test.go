package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Batch round 32, Child6: an entry marked assume-unchanged or skip-worktree
// is found, so a child holding one carries nothing.
func TestAHiddenIndexEntryIsFound(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	os.WriteFile(filepath.Join(root, "a.go"), []byte("a\n"), 0o644)
	os.WriteFile(filepath.Join(root, "b.go"), []byte("b\n"), 0o644)
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	capture := func(args ...string) ([]byte, error) {
		return exec.Command("git", append([]string{"-C", root}, args...)...).Output()
	}
	if hidden, err := hiddenIndexEntry(capture); err != nil || hidden != "" {
		t.Fatalf("a plain index: %q %v", hidden, err)
	}
	git("update-index", "--assume-unchanged", "b.go")
	if hidden, err := hiddenIndexEntry(capture); err != nil || hidden != "b.go" {
		t.Fatalf("Child6: an assume-unchanged entry: %q %v", hidden, err)
	}
	git("update-index", "--no-assume-unchanged", "b.go")
	git("update-index", "--skip-worktree", "a.go")
	if hidden, err := hiddenIndexEntry(capture); err != nil || hidden != "a.go" {
		t.Fatalf("Child6: a skip-worktree entry: %q %v", hidden, err)
	}
}
