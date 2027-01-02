package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 35, reclaims J16: a registration the prune would refuse, an
// index lock in it, is not listed as prunable by the dry run: it is said
// kept.
func TestTheListingSharesThePrunesEligibility(t *testing.T) {
	root := committedRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	worktree := filepath.Join(tmp, "pose-review-run-82", "worktree")
	registeredGone(t, root, worktree)
	dir, err := worktreeAdminDir(root, worktree)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.lock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got := cleanupPrunableRegistrations(root, false)
	if len(got.Prunable) != 0 || len(got.Kept) != 1 || !strings.Contains(got.Kept[0], "index.lock") {
		t.Fatalf("J16: the dry run lists what the prune refuses: %+v", got)
	}
}

// Batch round 35, reclaims J7: a retention setting that cannot be read
// collects nothing by age; the default never stands in for it.
func TestAnUnreadableRetentionCollectsNothingByAge(t *testing.T) {
	root := newGitRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	old := oldLeftover(t, tmp, "pose-index-12")
	settings := filepath.Join(posemodel.InstancePath(root, "policy"), settingapi.SettingsPolicyFile)
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	var report cleanupReport
	{
		var out, errB bytes.Buffer
		invocationIn(root).cmdCleanup([]string{"--apply", "--json"}, &out, &errB)
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatalf("%v: %s %s", err, out.String(), errB.String())
		}
	}
	if _, err := os.Lstat(old); err != nil || report.Removed != 0 {
		t.Fatalf("J7: an unreadable retention collected by age: removed=%d note=%q %v", report.Removed, report.Note, err)
	}
}

// Batch round 35, reclaims J5: forgetting the batch worktree never removes a
// clean checkout present at the path.
func TestForgettingTheBatchWorktreeKeepsACleanCheckout(t *testing.T) {
	t.Parallel()
	root := committedRepo(t)
	w := filepath.Join(t.TempDir(), "batch")
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", w).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	forgetBatchWorktree(root, w)
	if _, err := os.Lstat(filepath.Join(w, ".git")); err != nil {
		t.Fatalf("J5: a clean checkout at the batch path was removed: %v", err)
	}
}

// Batch round 35, reclaims J17: with the worktree gone, its registration is
// retired before the merged branch is deleted, which Git otherwise refuses.
func TestTheRegistrationIsRetiredBeforeTheBranch(t *testing.T) {
	t.Parallel()
	root := committedRepo(t)
	w := filepath.Join(t.TempDir(), "batch")
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "-b", "pose-batch/x", w).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	os.RemoveAll(w)
	forgetBatchWorktree(root, w)
	if out, err := exec.Command("git", "-C", root, "branch", "-d", "pose-batch/x").CombinedOutput(); err != nil {
		t.Fatalf("J17: the branch cannot be deleted after the registration is retired: %v %s", err, out)
	}
}

// Batch round 35, reclaims J12: a registration the recovery cannot retire
// is said, not passed over.
func TestARegistrationThatCannotBeRetiredIsSaid(t *testing.T) {
	t.Parallel()
	root := committedRepo(t)
	w := filepath.Join(t.TempDir(), "batch")
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", w).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if out, err := exec.Command("git", "-C", root, "worktree", "lock", w).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	os.RemoveAll(w)
	if err := forgetBatchWorktree(root, w); err == nil {
		t.Fatal("J12: a locked registration left behind was reported retired")
	}
	if err := forgetBatchWorktree(root, filepath.Join(t.TempDir(), "never")); err != nil {
		t.Fatalf("J12: an unlisted registration is a failure: %v", err)
	}
}

// removeGoneCheckout removes a fixture checkout as the engine's collection
// does: an engine runtime's checkout goes with its runtime directory.
func removeGoneCheckout(w string) error {
	if posemodel.LeftoverFamilyOf(filepath.Base(filepath.Dir(w))) != "" {
		return os.RemoveAll(filepath.Dir(w))
	}
	return os.RemoveAll(w)
}

// Batch round 36, reclaims K3: while the registration of an engine
// runtime's checkout is removed, the runtime's name is held, so no checkout
// comes back below it; a runtime still there keeps its registration.
func TestARuntimeStillThereKeepsItsRegistration(t *testing.T) {
	root := committedRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	w := filepath.Join(tmp, "pose-review-run-83", "worktree")
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", w).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	os.RemoveAll(w)
	if _, err := pruneWorktreeRegistration(root, w); err == nil {
		t.Fatal("K3: a registration whose runtime is still there was removed")
	}
	os.RemoveAll(filepath.Dir(w))
	if _, err := pruneWorktreeRegistration(root, w); err != nil {
		t.Fatalf("K3: a gone runtime's registration was kept: %v", err)
	}
	if _, err := os.Lstat(filepath.Dir(w)); !os.IsNotExist(err) {
		t.Fatalf("K3: the held name stayed: %v", err)
	}
}

// Batch round 36, reclaims K10: a batch record that outlived its worktree
// does not claim an unrelated checkout that reused the path on another
// branch.
func TestABatchRecordDoesNotClaimAnotherBranchesCheckout(t *testing.T) {
	root := committedRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	id := "20261213T000000-abcdef12"
	sibling := filepath.Join(filepath.Dir(root), "."+filepath.Base(root)+".pose-batch-"+id)
	dir, err := batchGitDir(root)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(dir, 0o755)
	own, _ := json.Marshal(reviewBatch{Schema: reviewBatchSchema, ID: id, Branch: "pose-batch/" + id, Worktree: sibling, Origin: "main"})
	os.WriteFile(batchRecordPath(dir, id), own, 0o644)
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "-b", "unrelated", sibling).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	t.Cleanup(func() { os.RemoveAll(sibling) })
	os.RemoveAll(sibling)
	if got := cleanupPrunableRegistrations(root, false); len(got.Prunable) != 0 {
		t.Fatalf("K10: an unrelated branch's checkout was claimed: %+v", got)
	}
}

// Batch round 37, reclaims S4: a clean checkout that comes back at the
// batch path after the check is never deleted by the removal.
func TestACheckoutReturningDuringTheRemovalIsKept(t *testing.T) {
	root := committedRepo(t)
	w := filepath.Join(t.TempDir(), "batch")
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", w).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	aside := filepath.Join(t.TempDir(), "aside")
	if err := os.Rename(w, aside); err != nil {
		t.Fatal(err)
	}
	beforeRegistrationRetire = func() { os.Rename(aside, w) }
	defer func() { beforeRegistrationRetire = nil }()
	if err := forgetBatchWorktree(root, w); err == nil {
		t.Fatal("S4: a returning checkout's registration was reported retired")
	}
	if _, err := os.Lstat(filepath.Join(w, ".git")); err != nil {
		t.Fatalf("S4: a clean checkout returning during the removal was deleted: %v", err)
	}
}

// Batch round 39, reclaims Z2: the registration of a gone checkout is
// retired without its path ever being touched: a checkout with edits put
// back there after the check keeps every file, and a gone one's
// registration is retired.
func TestARetiredRegistrationNeverTouchesItsPath(t *testing.T) {
	root := committedRepo(t)
	w := filepath.Join(t.TempDir(), "batch")
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", w).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	aside := filepath.Join(t.TempDir(), "aside")
	if err := os.Rename(w, aside); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(aside, "edit.txt"), []byte("work"), 0o644)
	beforeRegistrationRetire = func() { os.Rename(aside, w) }
	if err := forgetBatchWorktree(root, w); err == nil {
		t.Fatal("Z2: a returning checkout's registration was reported retired")
	}
	beforeRegistrationRetire = nil
	if raw, err := os.ReadFile(filepath.Join(w, "edit.txt")); err != nil || string(raw) != "work" {
		t.Fatalf("Z2: an edit in a returning checkout was lost: %v", err)
	}
	os.RemoveAll(w)
	if err := forgetBatchWorktree(root, w); err != nil {
		t.Fatalf("Z2: the registration was not retired: %v", err)
	}
	if out, _ := exec.Command("git", "-C", root, "worktree", "list", "--porcelain").Output(); strings.Contains(string(out), w) {
		t.Fatalf("Z2: the registration is still listed: %s", out)
	}
	if _, err := os.Lstat(w); !os.IsNotExist(err) {
		t.Fatalf("Z2: the retirement made something at the path: %v", err)
	}
}
