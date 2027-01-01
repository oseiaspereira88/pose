package delivery

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 20, attribution-follows-head F1: a log that failed for another
// reason than an unborn HEAD keeps its error, even when the confirmation
// itself cannot be read.
func TestAFailedTrailerLogIsNotAnEmptyHistory(t *testing.T) {
	_, err := specTrailerLog(func(int, ...string) ([]byte, error) { return nil, context.DeadlineExceeded })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("F1: a timed-out history read became an empty one: %v", err)
	}
}

// Spec pose-attribution-follows-head R1: a trailer commit only another ref
// reaches (a backup branch) is not attributed to the checkout's change set,
// and is once HEAD reaches it.
func TestAttributionFollowsHead(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(file, slug string) string {
		if err := os.WriteFile(filepath.Join(root, file), []byte(file), 0o644); err != nil {
			t.Fatal(err)
		}
		git("add", file)
		git("commit", "-q", "-m", "change "+file, "-m", "POSE-Spec: "+slug)
		return git("rev-parse", "HEAD")
	}
	git("init", "-q", "-b", "main")
	onMain := commit("a.txt", "alpha")
	git("checkout", "-q", "-b", "backup")
	onBackup := commit("b.txt", "alpha")
	git("checkout", "-q", "main")
	specs, _, err := at(root).TrailerCommits()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(specs["alpha"], ","); got != onMain {
		t.Fatalf("alpha's commits on main are %q, want only %s (the backup's %s is another ref's)", got, onMain, onBackup)
	}
	git("merge", "-q", "--ff-only", "backup")
	specs, _, _ = at(root).TrailerCommits()
	if got := strings.Join(specs["alpha"], ","); got != onMain+","+onBackup {
		t.Fatalf("after the merge alpha's commits are %q", got)
	}
}

// An unborn HEAD attributes nothing instead of failing the read.
func TestAttributionOfAnUnbornHeadIsEmpty(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	specs, _, err := at(root).TrailerCommits()
	if err != nil || len(specs) != 0 {
		t.Fatalf("an unborn HEAD gave %v, %v", specs, err)
	}
}
