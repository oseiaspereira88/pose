package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 20, attribution-follows-head F1/F2: only a confirmed unborn
// HEAD reads as an empty history; a HEAD whose branch names a commit Git
// cannot read is an error, for the spec-facts reader too.
func TestOnlyAnUnbornHeadReadsAsNoHistory(t *testing.T) {
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	unborn := t.TempDir()
	git(unborn, "init", "-q", "-b", "main")
	if commits, err := SpecTrailerCommits(unborn, "x"); err != nil || len(commits) != 0 {
		t.Fatalf("F2: an unborn HEAD is not an empty history: %v %v", commits, err)
	}
	broken := t.TempDir()
	git(broken, "init", "-q", "-b", "main")
	git(broken, "commit", "-q", "--allow-empty", "-m", "x", "-m", "POSE-Spec: x")
	ref := filepath.Join(broken, ".git", "refs", "heads", "main")
	if err := os.WriteFile(ref, []byte(strings.Repeat("1", 40)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SpecTrailerCommits(broken, "x"); err == nil {
		t.Fatal("F1: a HEAD naming a missing commit read as an empty history")
	}
}
