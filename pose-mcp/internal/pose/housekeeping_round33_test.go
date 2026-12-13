package pose

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Batch round 33, N4 and N5: a run's lock is its lifetime on every
// platform: held, the directory is kept even when its recorded owner is
// gone; free, it is collected; the removal itself refuses a held lock.
func TestARuntimeLockDecidesALeftover(t *testing.T) {
	tmp := t.TempDir()
	dir := mkLeftover(t, tmp, "pose-review-run-0000000033", 100*time.Hour)
	writeOwnerFor(t, dir, func(o *StartLockOwner) { o.PID = 1 << 30; o.ProcessStart = "1" })
	release, err := holdRuntimeLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := os.Lstat(dir)
	if d, _, reason := leftoverDecision(dir, info, 1, time.Now()); d != LeftoverKeep {
		t.Fatalf("N4: a held runtime lock was overridden: %s", reason)
	}
	scan, err := ScanLeftovers(tmp, 1, time.Now())
	if err != nil || len(scan.Entries) != 1 {
		t.Fatalf("scan: %v %v", scan, err)
	}
	forced := scan.Entries[0]
	forced.Decision = LeftoverCollect
	if err := RemoveLeftover(tmp, forced); err == nil {
		t.Fatal("N4: a removal took a directory whose run holds its lock")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("the held directory is gone: %v", err)
	}
	release()
	if d, _, reason := leftoverDecision(dir, info, 1, time.Now()); d != LeftoverCollect {
		t.Fatalf("N5: a free runtime lock did not prove the run ended: %s", reason)
	}
}

// Batch round 33, N6: a write deep in the tree after the scan, which leaves
// the entry's own time unchanged, keeps the entry at its removal.
func TestALateDeepWriteKeepsTheEntryAtRemoval(t *testing.T) {
	tmp := t.TempDir()
	dir := mkLeftover(t, tmp, "pose-index-4242", 100*time.Hour)
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(sub, "f.txt")
	os.WriteFile(file, []byte("old\n"), 0o600)
	then := time.Now().Add(-100 * time.Hour)
	for _, p := range []string{file, sub, dir} {
		os.Chtimes(p, then, then)
	}
	scan, err := ScanLeftovers(tmp, 1, time.Now())
	if err != nil || len(scan.Entries) != 1 || scan.Entries[0].Decision != LeftoverCollect {
		t.Fatalf("fixture: %+v %v", scan, err)
	}
	// The write keeps sub's and dir's times: only the file changes.
	os.WriteFile(file, []byte("fresh\n"), 0o600)
	os.Chtimes(sub, then, then)
	if err := RemoveLeftover(tmp, scan.Entries[0]); err == nil {
		t.Fatal("N6: a tree written to after the scan was removed")
	}
	if raw, _ := os.ReadFile(file); string(raw) != "fresh\n" {
		t.Fatalf("N6: the fresh write was lost: %q", raw)
	}
}

// Batch round 33, N7: a link in the profile to shared storage leaves the
// lexical path inside the profile; its resolved location decides.
func TestALinkedProfileLocationIsNotTheUsers(t *testing.T) {
	home := t.TempDir()
	shared := t.TempDir()
	link := filepath.Join(home, "Temp")
	if err := os.Symlink(shared, link); err != nil {
		t.Skip("links unavailable:", err)
	}
	entry := filepath.Join(link, "pose-index-1")
	if err := os.Mkdir(entry, 0o700); err != nil {
		t.Fatal(err)
	}
	if !insideUserProfile(filepath.Dir(entry), home) {
		t.Fatal("fixture: the lexical path is not inside the profile")
	}
	if resolvedInsideProfile(entry, home) {
		t.Fatal("N7: an entry on shared storage linked from the profile was taken as the user's")
	}
	own := filepath.Join(home, "pose-index-2")
	if err := os.Mkdir(own, 0o700); err != nil {
		t.Fatal(err)
	}
	if !resolvedInsideProfile(own, home) {
		t.Fatal("an entry in the profile was not taken as the user's")
	}
}

// Batch round 33, N11: a tree a removal moved aside and could not finish is
// found again and collected by the next scan.
func TestAStrandedCollectingTreeIsFoundAgain(t *testing.T) {
	tmp := t.TempDir()
	dir := mkLeftover(t, tmp, "pose-index-4243.pose-collecting-0123456789ab", 100*time.Hour)
	scan, err := ScanLeftovers(tmp, 1, time.Now())
	if err != nil || len(scan.Entries) != 1 || scan.Entries[0].Decision != LeftoverCollect {
		t.Fatalf("N11: the stranded tree was not found or not collectable: %+v %v", scan, err)
	}
	if err := RemoveLeftover(tmp, scan.Entries[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("the stranded tree is still there: %v", err)
	}
	entries, _ := os.ReadDir(tmp)
	// The collectors' lock stays: removing a lock file would let two
	// collectors hold different ones (batch round 34, reclaims C2).
	if len(entries) != 1 || entries[0].Name() != collectorLockFile {
		t.Fatalf("the removal left %v", entries)
	}
}
