package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 33, N3: a registration is forgotten without touching any
// checkout: a worktree present again at its path when the prune runs keeps
// its registration and every file.
func TestAWorktreePresentAgainKeepsItsRegistrationAndFiles(t *testing.T) {
	root := newGitRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	if out, err := exec.Command("git", "-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "base").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	w := filepath.Join(tmp, "pose-review-run-79", "worktree")
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", w).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	edit := filepath.Join(w, "edit.txt")
	if err := os.WriteFile(edit, []byte("work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := pruneWorktreeRegistration(root, w); err == nil {
		t.Fatal("N3: a present worktree's registration was removed")
	}
	if raw, err := os.ReadFile(edit); err != nil || string(raw) != "work\n" {
		t.Fatalf("N3: the checkout lost its edit: %q %v", raw, err)
	}
	removeGoneCheckout(w)
	if _, err := pruneWorktreeRegistration(root, w); err != nil {
		t.Fatalf("a gone worktree's registration was not removed: %v", err)
	}
}

// Batch round 33, N14: the text output names each registration --apply
// would forget.
func TestCleanupTextNamesEachCandidate(t *testing.T) {
	t.Parallel()
	r := cleanupReport{Prune: &cleanupWorktreeRegistrations{Prunable: []string{"/tmp/pose-review-run-1/worktree"}, Entries: []cleanupRegistration{{Path: "/tmp/pose-review-run-1/worktree", Bytes: 2048, Reason: "gone"}}}}
	var out bytes.Buffer
	cleanupPrint(&out, r, cliLocale(""))
	if text := out.String(); !strings.Contains(text, `candidate="/tmp/pose-review-run-1/worktree"`) {
		t.Fatalf("N14: the candidate is not named:\n%s", text)
	}
}

// Batch round 33, reclaims N12: outside Git, cleanup lists and applies
// without asking Git for registrations, so neither exits for a Git error.
func TestCleanupOutsideGitChecksNoRegistration(t *testing.T) {
	dir := t.TempDir()
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	for _, args := range [][]string{{"--json"}, {"--apply", "--json"}} {
		var out, errB bytes.Buffer
		code := 0
		code = invocationIn(dir).cmdCleanup(args, &out, &errB)
		if code != 0 || strings.Contains(out.String(), "exit status 128") {
			t.Fatalf("N12 %v: exit %d: %s %s", args, code, out.String(), errB.String())
		}
	}
}
