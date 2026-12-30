package pose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

func writeOwnerFor(t *testing.T, dir string, mutate func(*StartLockOwner)) {
	t.Helper()
	operation := runtimeOwnerReviewOperation
	if leftoverFamilyOf(filepath.Base(dir)) == "task-runtime" {
		operation = runtimeOwnerTaskOperation
	}
	owner := currentStartLockOwner(t.TempDir(), "runtime:"+filepath.Base(dir), operation)
	if info, err := os.Lstat(dir); err == nil {
		owner.Directory = fileIdentity(info)
	}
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
	scanned, err := os.Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	change, _ := latestChange(dir, scanned.ModTime())
	entry := Leftover{Family: "index-scratch", Path: dir, Decision: LeftoverCollect, scanned: scanned, scannedChange: change}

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
	linkInfo, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if err := RemoveLeftover(tmp, Leftover{Path: link, Decision: LeftoverCollect, scanned: linkInfo}); err == nil {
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
	release, err := writeRuntimeOwner(dir, t.TempDir(), "test run")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	info, _ := os.Lstat(dir)
	if decision, _, reason := leftoverDecision(dir, info, 1, time.Now().Add(1000*time.Hour)); decision != LeftoverKeep {
		t.Fatalf("a running owner's directory is %s: %s", decision, reason)
	}
}

// TestAutoCollectFollowsTheSetting is R3 of pose-reclaims-its-own-leftovers
// (ADR 2026-12-12-engine-reclaims-leftovers-within-the-flow): the flow's own
// collection removes, by default, only a directory whose owner is proven
// gone; retention also removes an unowned one past the retention; off
// removes nothing; a live run's directory is kept in every mode.
func TestAutoCollectFollowsTheSetting(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("owner liveness is proven only on Linux")
	}
	for _, tc := range []struct {
		mode              string
		dead, unowned     bool // removed
		unproven, removed int
	}{
		{"", true, false, 1, 1},
		{settingapi.AutoCleanupProven, true, false, 1, 1},
		{settingapi.AutoCleanupRetention, true, true, 0, 2},
		{settingapi.AutoCleanupOff, false, false, 0, 0},
	} {
		t.Run("mode="+tc.mode, func(t *testing.T) {
			root := t.TempDir()
			if tc.mode != "" {
				if err := os.MkdirAll(filepath.Join(root, ".pose", "policy"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, ".pose", "policy", settingapi.SettingsPolicyFile), []byte(`{"schema_version":1,"values":{"`+settingapi.SettingHousekeepingAutoCleanup+`":"`+tc.mode+`"}}`), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			tmp := t.TempDir()
			dead := mkLeftover(t, tmp, "pose-review-run-0123456789", 0)
			writeOwnerFor(t, dead, func(o *StartLockOwner) { o.BootID = "an-earlier-boot" })
			live := mkLeftover(t, tmp, "pose-review-run-abcdefabcd", 0)
			writeOwnerFor(t, live, nil)
			unowned := mkLeftover(t, tmp, "pose-index-456", 100*time.Hour)

			got := AutoCollectLeftovers(root, tmp, time.Now())
			want := tc.mode
			if want == "" {
				want = settingapi.AutoCleanupProven
			}
			if got.Mode != want || got.Note != "" {
				t.Fatalf("mode %q note %q, want %q", got.Mode, got.Note, want)
			}
			if len(got.Removed) != tc.removed || got.Unproven != tc.unproven || len(got.Failed) != 0 {
				t.Fatalf("removed %d unproven %d failed %v, want %d and %d", len(got.Removed), got.Unproven, got.Failed, tc.removed, tc.unproven)
			}
			for path, removed := range map[string]bool{dead: tc.dead, unowned: tc.unowned, live: false} {
				_, err := os.Lstat(path)
				if gone := os.IsNotExist(err); gone != removed {
					t.Errorf("%s: removed=%v, want %v", path, gone, removed)
				}
			}
			if tc.removed > 0 && got.Freed < int64(10*tc.removed) {
				t.Errorf("freed %d bytes, want the size of the removed files", got.Freed)
			}
		})
	}
}

// Batch round 32, N15: an entry the flow's own collection cannot judge is
// reported, as pose cleanup reports it, not dropped.
func TestAutoCollectReportsWhatItCannotJudge(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads past directory permissions")
	}
	tmp := t.TempDir()
	mkLeftover(t, tmp, "pose-index-789", 100*time.Hour)
	if err := os.Chmod(tmp, 0o600); err != nil { // names readable, entries not
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(tmp, 0o755) })
	got := AutoCollectLeftovers(t.TempDir(), tmp, time.Now())
	if len(got.Problems) != 1 || !strings.Contains(got.Problems[0], "pose-index-789") {
		t.Fatalf("N15: the unjudged entry was not reported: %+v", got)
	}
}

// Batch round 32, N43: the retention the reports state is the clamped one
// the decision uses.
func TestTheStatedRetentionIsTheClampedOne(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".pose", "policy"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".pose", "policy", settingapi.SettingsPolicyFile), []byte(`{"schema_version":1,"values":{"`+settingapi.SettingHousekeepingUnownedRetentionHours+`":2562048}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if n, err := HousekeepingRetentionHours(root); err != nil || n != maxRetentionHours {
		t.Fatalf("N43: retention %d (%v), want %d", n, err, maxRetentionHours)
	}
}

func TestScanLeftoverTreeAgeAndBytes(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "deep", "output")
	if err := os.Mkdir(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour).Truncate(time.Second)
	if err := os.Chtimes(file, later, later); err != nil {
		t.Fatal(err)
	}
	if changed, size, ok := scanLeftoverTree(root, time.Time{}); !ok || !changed.Equal(later) || size != 4 {
		t.Fatal(changed, size, ok)
	}
	if _, _, ok := scanLeftoverTree(file+".missing", time.Time{}); ok {
		t.Fatal("missing tree considered complete")
	}
}
