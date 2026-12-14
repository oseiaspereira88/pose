package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func oldLeftover(t *testing.T, parent, name string) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	then := time.Now().Add(-200 * time.Hour)
	for _, p := range []string{filepath.Join(dir, "sub"), dir} {
		if err := os.Chtimes(p, then, then); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestCleanupListsThenApplies is R2 of pose-reclaims-its-own-leftovers: without
// --apply nothing is removed; with it, the collectable entries go, a recent
// one without owner stays, and so does a directory the engine did not name.
func TestCleanupListsThenApplies(t *testing.T) {
	root := newGitRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	old := oldLeftover(t, tmp, "pose-index-11")
	recent := filepath.Join(tmp, "pose-task-run-22")
	if err := os.Mkdir(recent, 0o700); err != nil {
		t.Fatal(err)
	}
	foreign := oldLeftover(t, tmp, "not-pose-33")

	run := func(args ...string) cleanupReport {
		t.Helper()
		var report cleanupReport
		inDir(t, root, func() {
			var out, errB bytes.Buffer
			if code := cmdCleanup(append(args, "--json"), &out, &errB); code != 0 {
				t.Fatalf("pose cleanup %v: exit %d: %s", args, code, errB.String())
			}
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatalf("gc json: %v: %s", err, out.String())
			}
		})
		return report
	}
	listed := run()
	if count, _ := listed.Scan.Collectable(); count != 1 || len(listed.Scan.Entries) != 2 {
		t.Fatalf("scan = %+v, want the old entry collectable and the recent one kept", listed.Scan.Entries)
	}
	if _, err := os.Lstat(old); err != nil {
		t.Fatalf("pose cleanup without --apply removed %s", old)
	}
	applied := run("--apply")
	if applied.Removed != 1 {
		t.Fatalf("removed = %d, want 1: %+v", applied.Removed, applied)
	}
	if _, err := os.Lstat(old); !os.IsNotExist(err) {
		t.Fatalf("the collectable entry is still there: %v", err)
	}
	for _, kept := range []string{recent, foreign} {
		if _, err := os.Lstat(kept); err != nil {
			t.Fatalf("%s was removed: %v", kept, err)
		}
	}
}

// TestDoctorWarnsAboutLeftovers is R4: past the threshold, pose doctor
// warns and names pose cleanup --apply.
func TestDoctorWarnsAboutLeftovers(t *testing.T) {
	root := newGitRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	if level, _, _ := doctorLeftovers(root, localeEN); level != "ok" {
		t.Fatalf("an empty TMPDIR is %q, want ok", level)
	}
	for i := 0; i < doctorLeftoverWarnCount; i++ {
		oldLeftover(t, tmp, fmt.Sprintf("pose-index-%d", 1000+i))
	}
	// At exactly the threshold it is still fine: the reference says the
	// warning comes past it (batch round 31, Threshold).
	if level, _, _ := doctorLeftovers(root, localeEN); level != "ok" {
		t.Fatalf("Threshold: exactly %d entries is %q, want ok", doctorLeftoverWarnCount, level)
	}
	oldLeftover(t, tmp, "pose-index-2")
	level, message, hint := doctorLeftovers(root, localeEN)
	if level != "warn" || !strings.Contains(hint, "pose cleanup --apply") || !strings.Contains(message, "21 collectable") {
		t.Fatalf("doctor = %q %q %q, want a warning naming pose cleanup --apply", level, message, hint)
	}
}

// Batch round 31, Status: a prune Git refused fails cleanup --apply.
func TestCleanupFailsWhenThePruneFails(t *testing.T) {
	root := newGitRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	gone := filepath.Join(tmp, "pose-review-run-77", "worktree")
	if out, err := exec.Command("git", "-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "base").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", gone).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	removeGoneCheckout(gone)
	prior := pruneWorktreeRegistration
	t.Cleanup(func() { pruneWorktreeRegistration = prior })
	pruneWorktreeRegistration = func(string, string) ([]byte, error) {
		return []byte("fatal: refused"), errors.New("exit status 128")
	}
	var code int
	var out, errB bytes.Buffer
	inDir(t, root, func() { code = cmdCleanup([]string{"--apply", "--json"}, &out, &errB) })
	var report cleanupReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("json: %v %s", err, out.String())
	}
	if report.Prune == nil || report.Prune.Error == "" || len(report.Prune.Prunable) == 0 {
		t.Fatalf("fixture: the prune did not fail: %+v", report.Prune)
	}
	if code == 0 {
		t.Fatal("Status: cleanup --apply succeeded with a failed prune")
	}
}

// isolateTempDir points every variable os.TempDir reads on any platform at
// dir and verifies it took effect, before a test collects there: Windows
// reads TMP and TEMP, not TMPDIR (batch round 32, N7).
func isolateTempDir(t *testing.T, dir string) {
	t.Helper()
	for _, v := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(v, dir)
	}
	if got := os.TempDir(); filepath.Clean(got) != filepath.Clean(dir) {
		t.Fatalf("N7: the temporary directory is %s, not the isolated %s", got, dir)
	}
}

// Batch round 32, N2: cleanup forgets only the engine's own registrations
// whose worktree is gone; a user's missing worktree and a locked engine one
// stay registered.
func TestCleanupForgetsOnlyTheEnginesRegistrations(t *testing.T) {
	root := newGitRepo(t)
	tmp := t.TempDir()
	isolateTempDir(t, tmp)
	if out, err := exec.Command("git", "-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "base").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	base := t.TempDir()
	// The engine's review runtime checkout is the worktree directory of a
	// review-runtime leftover directly in the temporary directory; an
	// engine-shaped ancestor elsewhere does not qualify a user's worktree
	// (batch round 33, N2).
	engine := filepath.Join(tmp, "pose-review-run-77", "worktree")
	locked := filepath.Join(tmp, "pose-review-run-78", "worktree")
	user := filepath.Join(base, "unmounted", "work")
	shaped := filepath.Join(base, "pose-review-run-80", "worktree")
	for _, w := range []string{engine, locked, user, shaped} {
		if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", w).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	if out, err := exec.Command("git", "-C", root, "worktree", "lock", locked).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	for _, w := range []string{engine, locked, user, shaped} {
		removeGoneCheckout(w)
	}
	var out, errB bytes.Buffer
	var code int
	inDir(t, root, func() { code = cmdCleanup([]string{"--apply", "--json"}, &out, &errB) })
	if code != 0 {
		t.Fatalf("cleanup: %d %s %s", code, out.String(), errB.String())
	}
	list, err := exec.Command("git", "-C", root, "worktree", "list", "--porcelain").Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(list), engine+"\n") {
		t.Fatalf("the engine's gone registration is still there:\n%s", list)
	}
	if !strings.Contains(string(list), user+"\n") || !strings.Contains(string(list), locked+"\n") || !strings.Contains(string(list), shaped+"\n") {
		t.Fatalf("N2: cleanup forgot a user's or a locked registration:\n%s", list)
	}
}
