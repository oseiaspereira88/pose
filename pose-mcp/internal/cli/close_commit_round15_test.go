package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func commitFixtureRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"commit", "-q", "--allow-empty", "-m", "base"}} {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=f", "GIT_AUTHOR_EMAIL=f@example.invalid", "GIT_COMMITTER_NAME=f", "GIT_COMMITTER_EMAIL=f@example.invalid")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	withCommitIdentity(t, root)
	return root
}

func fixtureGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// Batch round 15, close-orders N15: an inventoried name is a literal path.
func TestACommitTakesItsPathsLiterally(t *testing.T) {
	t.Parallel()
	root := commitFixtureRepo(t)
	for _, name := range []string{"a*", "ab"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := commitPaths(root, []string{"a*"}, "only the star", "batch"); err != nil {
		t.Fatal(err)
	}
	if got := fixtureGit(t, root, "show", "--name-only", "--format=", "HEAD"); got != "a*" {
		t.Fatalf("a pattern selected a sibling: %q", got)
	}
}

// Batch round 15, close-orders N10: a failed commit leaves staged what was
// staged before it.
func TestAFailedCommitKeepsWhatWasStaged(t *testing.T) {
	t.Parallel()
	root := commitFixtureRepo(t)
	for _, name := range []string{"staged", "fresh"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fixtureGit(t, root, "add", "staged")
	hook := filepath.Join(root, ".git", "hooks", "commit-msg")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := commitPaths(root, []string{"fresh", "staged"}, "refused", "batch"); err == nil {
		t.Fatal("the refused commit reported success")
	}
	if got := fixtureGit(t, root, "diff", "--cached", "--name-only"); got != "staged" {
		t.Fatalf("the index after a failed commit is %q, want only what was staged before", got)
	}
}

// Batch round 15, close-orders N6/N12: an empty --commit-records is refused,
// and a padded scope cannot pass the same-slug guard.
func TestCommitRecordsValidatesWhatItIsGiven(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	if code, out := runPose(t, root, "close", "spec:bundle", "--apply", "--commit-records", ""); code == 0 || !strings.Contains(out, "--commit-records") {
		t.Fatalf("an empty --commit-records was taken as absent: %d %s", code, out)
	}
	if code, out := runPose(t, root, "close", " spec:bundle ", "--apply", "--commit-records", "bundle"); code == 0 || !strings.Contains(out, "names the closed spec itself") {
		t.Fatalf("a padded scope passed the same-slug guard: %d %s", code, out)
	}
}

// Batch round 15, close-orders N13: no record is committed for a spec that
// does not resolve.
func TestNoRecordIsCommittedForAnUnknownSpec(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	withCommitIdentity(t, root)
	record := filepath.Join(root, ".pose/review-runs/rrn-0123456789abcdef.json")
	if err := os.MkdirAll(filepath.Dir(record), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, []byte(`{"run_id":"rrn-0123456789abcdef"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := fixtureGit(t, root, "rev-parse", "HEAD")
	if code, out := runPose(t, root, "close", "spec:no-such-spec", "--apply", "--commit-records", "batch"); code == 0 || fixtureGit(t, root, "rev-parse", "HEAD") != before {
		t.Fatalf("records were committed for an unknown spec: %d %s", code, out)
	}
}

// Batch round 27, N806: a path staged with content other than the working
// tree's is refused before the index changes; its staged content stays.
func TestACommitRefusesToOverwriteStagedContent(t *testing.T) {
	t.Parallel()
	root := commitFixtureRepo(t)
	path := filepath.Join(root, "record")
	if err := os.WriteFile(path, []byte("staged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fixtureGit(t, root, "add", "record")
	if err := os.WriteFile(path, []byte("worktree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := commitPaths(root, []string{"record"}, "refused", "batch"); err == nil || !strings.Contains(err.Error(), "staged with content other") {
		t.Fatalf("N806: staged content was overwritten: %v", err)
	}
	if got := fixtureGit(t, root, "show", ":record"); got != "staged" {
		t.Fatalf("N806: the staged content is now %q", got)
	}
}
