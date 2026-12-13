package pose

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Batch round 32, N3: only the names os.MkdirTemp and a review attempt
// produce belong to a family.
func TestOnlyCanonicalLeftoverNamesBelongToAFamily(t *testing.T) {
	for name, want := range map[string]string{
		"pose-index-123456789":            "index-scratch",
		"pose-index-4294967295":           "index-scratch",
		"pose-index-4294967296":           "",
		"pose-index-123456789012345":      "",
		"pose-index-0123":                 "",
		"pose-review-run-0a1b2c3d4e":      "review-runtime",
		"pose-review-run-0123456789":      "review-runtime",
		"pose-review-run-77":              "review-runtime",
		"pose-task-run-0a1b2c3d4e":        "",
		"pose-publish-99":                 "publish-scratch",
		"pose-extension-catalog-12345678": "extension-catalog-scratch",
	} {
		if got := leftoverFamilyOf(name); got != want {
			t.Errorf("N3: %s is %q, want %q", name, got, want)
		}
	}
}

// Batch round 32, N8: where no owner can be read, only a temporary
// directory inside the user's profile is the user's.
func TestOnlyTheProfileTempDirIsTheUsers(t *testing.T) {
	home := t.TempDir()
	for dir, want := range map[string]bool{
		home:                                   true,
		filepath.Join(home, "AppData", "Temp"): true,
		filepath.Dir(home):                     false,
		filepath.Join(home+"x", "Temp"):        false,
		"relative":                             false,
	} {
		if got := insideUserProfile(dir, home); got != want {
			t.Errorf("N8: %s inside %s is %v", dir, home, got)
		}
	}
	if insideUserProfile(home, "") {
		t.Error("N8: an unknown profile holds a directory")
	}
}

// Batch round 32, N5: a change deep in the tree keeps an unowned entry, and
// a tree that cannot be inspected is kept.
func TestADeepChangeKeepsAnUnownedEntry(t *testing.T) {
	tmp := t.TempDir()
	entry := filepath.Join(tmp, "pose-index-4242")
	deep := filepath.Join(entry, "worktree", "sub")
	if err := os.MkdirAll(deep, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deep, "file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-100 * time.Hour)
	for _, p := range []string{deep, filepath.Join(entry, "worktree"), entry} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Lstat(entry)
	if err != nil {
		t.Fatal(err)
	}
	if d, _, reason := leftoverDecision(entry, info, 72, time.Now()); d != LeftoverKeep {
		t.Fatalf("N5: a file changed now deep in the tree was collected: %s", reason)
	}
	if err := os.Chtimes(filepath.Join(deep, "file"), old, old); err != nil {
		t.Fatal(err)
	}
	if d, _, reason := leftoverDecision(entry, info, 72, time.Now()); d != LeftoverCollect {
		t.Fatalf("an unchanged tree is kept: %s", reason)
	}
}

// Batch round 32, N4: an owner file that names another directory, or an
// operation or schema the engine does not write, proves nothing.
func TestACopiedOwnerFileProvesNothing(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("owner liveness is proven only on Linux")
	}
	tmp := t.TempDir()
	for name, mutate := range map[string]func(*StartLockOwner){
		"pose-review-run-0000000001": func(o *StartLockOwner) { o.Resource = "runtime:pose-review-run-0000000002" },
		"pose-review-run-0000000003": func(o *StartLockOwner) { o.Operation = runtimeOwnerTaskOperation },
		"pose-review-run-0000000004": func(o *StartLockOwner) { o.SchemaVersion = 0 },
		"pose-index-77":              nil,
	} {
		dir := mkLeftover(t, tmp, name, 0)
		writeOwnerFor(t, dir, func(o *StartLockOwner) {
			o.BootID = "an-earlier-boot"
			if mutate != nil {
				mutate(o)
			}
		})
		info, err := os.Lstat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if d, _, reason := leftoverDecision(dir, info, 72, time.Now()); d != LeftoverKeep {
			t.Errorf("N4: %s was collected on an owner that is not its own: %s", name, reason)
		}
	}
	dir := mkLeftover(t, tmp, "pose-review-run-0000000005", 0)
	writeOwnerFor(t, dir, func(o *StartLockOwner) { o.BootID = "an-earlier-boot" })
	info, _ := os.Lstat(dir)
	if d, _, reason := leftoverDecision(dir, info, 72, time.Now()); d != LeftoverCollect {
		t.Fatalf("its own dead owner does not collect it: %s", reason)
	}
}

// Batch round 32, N1: a removal takes only the object its scan judged; a
// directory created at the name since stays, and one another collector took
// is reported gone, not removed.
func TestARemovalTakesOnlyTheScannedObject(t *testing.T) {
	tmp := t.TempDir()
	dir := mkLeftover(t, tmp, "pose-index-31", 100*time.Hour)
	scan, err := ScanLeftovers(tmp, 72, time.Now())
	if err != nil || len(scan.Entries) != 1 || scan.Entries[0].Decision != LeftoverCollect {
		t.Fatalf("fixture: %+v %v", scan, err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := RemoveLeftover(tmp, scan.Entries[0]); !errors.Is(err, ErrLeftoverGone) {
		t.Fatalf("N1: an entry another collector took: %v", err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := RemoveLeftover(tmp, scan.Entries[0]); err == nil {
		t.Fatal("N1: the directory a resume created at the name was removed")
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		t.Fatalf("N1: the new directory is not back in place: %v", err)
	}
	if entries, _ := os.ReadDir(tmp); len(entries) != 1 {
		t.Fatalf("the move aside left %d entries", len(entries))
	}
}

// Batch round 32, N9: where an owner's exit cannot be proven, the retention
// judges a directory with an owner file.
func TestAnUnprovableOwnerFallsToTheRetention(t *testing.T) {
	tmp := t.TempDir()
	dir := mkLeftover(t, tmp, "pose-review-run-0000000009", 100*time.Hour)
	writeOwnerFor(t, dir, func(o *StartLockOwner) { o.Host = "another-host.invalid"; o.MachineID = "another-machine" })
	old := time.Now().Add(-100 * time.Hour)
	for _, p := range []string{filepath.Join(dir, runtimeOwnerFile), dir} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if liveness, _ := probeStartLockOwner(func() StartLockOwner {
		raw, _ := os.ReadFile(filepath.Join(dir, runtimeOwnerFile))
		var o StartLockOwner
		_ = json.Unmarshal(raw, &o)
		return o
	}()); liveness != LockOwnerUnknown {
		t.Skipf("fixture: the owner probes %s here", liveness)
	}
	prior := ownerLivenessProvable
	t.Cleanup(func() { ownerLivenessProvable = prior })
	ownerLivenessProvable = true
	if d, _, _ := leftoverDecision(dir, info, 72, time.Now()); d != LeftoverKeep {
		t.Fatal("an unknown owner is collected where liveness is provable")
	}
	ownerLivenessProvable = false
	if d, basis, reason := leftoverDecision(dir, info, 72, time.Now()); d != LeftoverCollect || basis != LeftoverBasisRetention {
		t.Fatalf("N9: an owner no platform proof judges never expires: %s %s", basis, reason)
	}
	if d, _, _ := leftoverDecision(dir, info, 200, time.Now()); d != LeftoverKeep {
		t.Fatal("N9: the retention does not hold an unprovable owner's directory")
	}
}
