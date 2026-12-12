package pose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func writeOwnerFor(t *testing.T, dir string, mutate func(*StartLockOwner)) {
	t.Helper()
	owner := currentStartLockOwner(t.TempDir(), "runtime:test", "test")
	if mutate != nil {
		mutate(&owner)
	}
	raw, err := json.Marshal(owner)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, runtimeOwnerFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func mkLeftover(t *testing.T, parent, name string, age time.Duration) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "output.txt"), []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	if age > 0 {
		then := time.Now().Add(-age)
		for _, p := range []string{filepath.Join(dir, "output.txt"), dir} {
			if err := os.Chtimes(p, then, then); err != nil {
				t.Fatal(err)
			}
		}
	}
	return dir
}

// TestLeftoversAreJudgedByOwnerOrRetention is R1 and R5 of
// pose-reclaims-its-own-leftovers: a directory whose owner is gone is
// collected, a live owner's is kept, and one without an owner waits for the
// retention; names the engine does not give, and links, are not touched.
func TestLeftoversAreJudgedByOwnerOrRetention(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("owner liveness is proven only on Linux")
	}
	tmp := t.TempDir()
	dead := mkLeftover(t, tmp, "pose-review-run-0123456789", 0)
	writeOwnerFor(t, dead, func(o *StartLockOwner) { o.BootID = "an-earlier-boot" })
	live := mkLeftover(t, tmp, "pose-review-run-abcdefabcd", 0)
	writeOwnerFor(t, live, nil)
	fresh := mkLeftover(t, tmp, "pose-task-run-123", time.Hour)
	old := mkLeftover(t, tmp, "pose-index-456", 100*time.Hour)
	mkLeftover(t, tmp, "someone-elses-dir", 100*time.Hour)
	mkLeftover(t, tmp, "pose-review-run-x_y", 100*time.Hour)
	if err := os.Symlink(old, filepath.Join(tmp, "pose-publish-789")); err != nil {
		t.Fatal(err)
	}

	scan, err := ScanLeftovers(tmp, 72, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range scan.Entries {
		got[e.Path] = e.Decision
		if e.Bytes < 10 {
			t.Errorf("%s: %d bytes, want the size of its files", e.Path, e.Bytes)
		}
	}
	want := map[string]string{dead: LeftoverCollect, live: LeftoverKeep, fresh: LeftoverKeep, old: LeftoverCollect}
	if len(got) != len(want) {
		t.Fatalf("scan judged %v, want exactly %v", got, want)
	}
	for path, decision := range want {
		if got[path] != decision {
			t.Errorf("%s: %q, want %q", filepath.Base(path), got[path], decision)
		}
	}
	if count, _ := scan.Collectable(); count != 2 {
		t.Errorf("collectable = %d, want 2", count)
	}
}

// TestRemoveLeftoverIsConfined is R2: only an entry decided collect, still an
// engine-named directory of this user in the scanned directory, is removed,
// read-only directories inside it included.
func TestRemoveLeftoverIsConfined(t *testing.T) {
	tmp := t.TempDir()
	dir := mkLeftover(t, tmp, "pose-index-1", 100*time.Hour)
	locked := filepath.Join(dir, "worktree", "objects")
	if err := os.MkdirAll(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(locked), 0o500); err != nil {
		t.Fatal(err)
	}
	entry := Leftover{Family: "index-scratch", Path: dir, Decision: LeftoverCollect}

	if err := RemoveLeftover(tmp, Leftover{Path: dir, Decision: LeftoverKeep, Reason: "in use"}); err == nil {
		t.Fatal("a kept entry was removed")
	}
	if err := RemoveLeftover(t.TempDir(), entry); err == nil {
		t.Fatal("an entry outside the scanned directory was removed")
	}
	outside := t.TempDir()
	link := filepath.Join(tmp, "pose-index-2")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if err := RemoveLeftover(tmp, Leftover{Path: link, Decision: LeftoverCollect}); err == nil {
		t.Fatal("a link replacing the entry was followed")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("the link's target is gone: %v", err)
	}
	if err := RemoveLeftover(tmp, entry); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("the leftover is still there: %v", err)
	}
}

// TestRuntimeOwnerNamesThisProcess: the owner file a run writes proves it
// live while it runs.
func TestRuntimeOwnerNamesThisProcess(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("owner liveness is proven only on Linux")
	}
	dir := t.TempDir()
	if err := writeRuntimeOwner(dir, t.TempDir(), "test run"); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Lstat(dir)
	if decision, reason := leftoverDecision(dir, info, 1, time.Now().Add(1000*time.Hour)); decision != LeftoverKeep {
		t.Fatalf("a running owner's directory is %s: %s", decision, reason)
	}
}
