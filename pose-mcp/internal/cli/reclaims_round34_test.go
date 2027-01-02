package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 34, reclaims C11: the publication's scratch records its live
// producer while the gates run, so housekeeping keeps it however long a
// gate only reads it.
func TestThePublishScratchRecordsItsProducer(t *testing.T) {
	recorded := false
	project, _ := publishFixture(t, false, func(name, dir, p string) (int, string) {
		if name == "validate" {
			_, err := os.Stat(filepath.Join(filepath.Dir(dir), ".pose-owner.json"))
			recorded = err == nil
		}
		return 0, "ok"
	})
	var lines publishLines
	publishSteps(project, "", "origin", &lines)
	if !recorded {
		t.Fatalf("C11: the publication's scratch records no producer: %v", lines.lines)
	}
}

// registeredGone registers a worktree at w in root's repository and
// removes its directory.
func registeredGone(t *testing.T, root, w string) {
	t.Helper()
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", w).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if err := removeGoneCheckout(w); err != nil {
		t.Fatal(err)
	}
}

func committedRepo(t *testing.T) string {
	t.Helper()
	root := newGitRepo(t)
	if out, err := exec.Command("git", "-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "base").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return root
}

// Batch round 34, reclaims C4: a registration holding an index or HEAD
// lock is kept; one without is removed with Git.
func TestARegistrationWithAGitLockIsKept(t *testing.T) {
	root := committedRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	w := filepath.Join(tmp, "pose-review-run-80", "worktree")
	registeredGone(t, root, w)
	dir, err := worktreeAdminDir(root, w)
	if err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, "index.lock")
	os.WriteFile(lock, nil, 0o644)
	if _, err := pruneWorktreeRegistration(root, w); err == nil {
		t.Fatal("C4: a registration holding index.lock was removed")
	}
	os.Remove(lock)
	if out, err := pruneWorktreeRegistration(root, w); err != nil {
		t.Fatalf("a gone registration was not removed: %v %s", err, out)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("the registration stayed: %v", err)
	}
}

// Batch round 34, reclaims C5 and C8: a batch-like name elsewhere, or one
// without its batch record, is not the engine's; a publication's gate
// checkout in the temporary directory is.
func TestOnlyTheEnginesRegistrationsQualify(t *testing.T) {
	root := committedRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	elsewhere := filepath.Join(t.TempDir(), ".other.pose-batch-20261212T123456-abcdef12")
	if _, ok := poseRegistration(root, elsewhere); ok {
		t.Fatal("C5: a batch-like name elsewhere qualified")
	}
	sibling := filepath.Join(filepath.Dir(root), "."+filepath.Base(root)+".pose-batch-20261212T123456-abcdef12")
	if _, ok := poseRegistration(root, sibling); ok {
		t.Fatal("C5: a batch worktree without its record qualified")
	}
	dir, err := batchGitDir(root)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(dir, 0o755)
	os.WriteFile(batchRecordPath(dir, "20261212T123456-abcdef12"), []byte("{}"), 0o644)
	// Batch round 35, reclaims J6: a record that is not this batch's, for
	// this worktree, does not make the registration the engine's.
	if _, ok := poseRegistration(root, sibling); ok {
		t.Fatal("J6: an empty record made a batch-like registration the engine's")
	}
	own, _ := json.Marshal(reviewBatch{Schema: reviewBatchSchema, ID: "20261212T123456-abcdef12", Branch: "pose-batch/20261212T123456-abcdef12", Worktree: sibling, Origin: "main"})
	os.WriteFile(batchRecordPath(dir, "20261212T123456-abcdef12"), own, 0o644)
	if _, ok := poseRegistration(root, sibling); !ok {
		t.Fatal("C5: the batch's own worktree did not qualify")
	}
	if _, ok := poseRegistration(root, filepath.Join(tmp, "pose-publish-77", "checkout-2")); !ok {
		t.Fatal("C8: a publication's gate checkout did not qualify")
	}
	if _, ok := poseRegistration(root, filepath.Join(tmp, "pose-publish-77", "elsewhere")); ok {
		t.Fatal("C8: another directory of a publication's scratch qualified")
	}
}

// Batch round 34, reclaims C19: each prunable registration carries the size
// of its metadata and why it is the engine's, in JSON and text.
func TestPrunableRegistrationsCarrySizeAndReason(t *testing.T) {
	root := committedRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	registeredGone(t, root, filepath.Join(tmp, "pose-review-run-81", "worktree"))
	got := cleanupPrunableRegistrations(root, false)
	if len(got.Entries) != 1 || got.Entries[0].Bytes <= 0 || !strings.Contains(got.Entries[0].Reason, "pose-review-run-81") {
		t.Fatalf("C19: %+v", got)
	}
	var out bytes.Buffer
	cleanupPrint(&out, cleanupReport{Prune: got}, cliLocale(""))
	if !strings.Contains(out.String(), "size=") || !strings.Contains(out.String(), "pose-review-run-81 is gone") {
		t.Fatalf("C19: the text omits the size or reason:\n%s", out.String())
	}
}

// Batch round 34, reclaims C6: forgetting the batch worktree's registration
// never deletes a checkout that came back with edits, and forgets a gone
// one.
func TestForgettingTheBatchWorktreeKeepsAReturnedCheckout(t *testing.T) {
	t.Parallel()
	root := committedRepo(t)
	w := filepath.Join(t.TempDir(), "batch")
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", w).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	edit := filepath.Join(w, "edit.txt")
	os.WriteFile(edit, []byte("work\n"), 0o644)
	forgetBatchWorktree(root, w)
	if raw, err := os.ReadFile(edit); err != nil || string(raw) != "work\n" {
		t.Fatalf("C6: the returned checkout lost its edit: %q %v", raw, err)
	}
	os.RemoveAll(w)
	forgetBatchWorktree(root, w)
	if _, err := worktreeAdminDir(root, w); err == nil {
		t.Fatal("C6: a gone worktree's registration stayed")
	}
}

// Batch round 37, reclaims S9: a registration whose runtime is still there
// and not collected is said kept in the inventory, not listed prunable.
func TestARegistrationInAKeptRuntimeIsSaidKept(t *testing.T) {
	root := committedRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	runtime := filepath.Join(tmp, "pose-review-run-82")
	registeredGone(t, root, filepath.Join(runtime, "worktree"))
	if err := os.MkdirAll(runtime, 0o700); err != nil {
		t.Fatal(err)
	}
	got := cleanupPrunableRegistrations(root, false)
	if len(got.Prunable) != 0 || len(got.Kept) != 1 || !strings.Contains(got.Kept[0], "is kept") {
		t.Fatalf("S9: a registration of a kept runtime was listed prunable: %+v", got)
	}
	if got := cleanupPrunableRegistrationsAfter(root, false, map[string]bool{runtime: true}); len(got.Prunable) != 1 {
		t.Fatalf("S9: a registration of a collected runtime was kept: %+v", got)
	}
}
