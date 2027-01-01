package pose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

func TestMaintenanceLimits(t *testing.T) {
	root := t.TempDir()
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("POSE_MAINTENANCE_ENTRIES", "1")
	t.Setenv("POSE_MAINTENANCE_BYTES", "20")
	mkLeftover(t, tmp, "pose-index-123", 0)
	mkLeftover(t, tmp, "pose-index-456", 0)
	for i, want := range []string{"pose-index-123", "pose-index-456"} {
		r, err := BeginMaintenance(root)
		if err != nil || r == nil {
			t.Fatal(err)
		}
		if other, err := BeginMaintenance(root); err == nil || other != nil {
			t.Fatal("concurrent round")
		}
		scan, err := scanMaintenance(root, tmp, 72, time.Now(), r)
		if err != nil || len(scan.Entries) != 1 || filepath.Base(scan.Entries[0].Path) != want {
			t.Fatalf("round %d: %+v %v", i, scan, err)
		}
		if r.Reserve(21) || !r.Reserve(20) || r.Reserve(1) {
			t.Fatal("bytes exceeded")
		}
		r.Finish(&AutoCleanup{})
		if last := LastMaintenance(root); last.Entries != 1 || last.Partial != "bytes" {
			t.Fatal(last)
		}
	}
	t.Setenv("POSE_MAINTENANCE_INTERVAL_SECONDS", "60")
	if r, err := BeginMaintenance(root); err != nil || r != nil {
		t.Fatal("cadence", err)
	}
}

func TestMaintenancePolicyRefusal(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".pose", "policy")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, settingapi.SettingsPolicyFile), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if r, err := BeginMaintenance(root); err == nil || r != nil {
		t.Fatal("invalid policy allowed")
	}
	if _, err := os.Stat(filepath.Join(root, ".pose", "cache")); !os.IsNotExist(err) {
		t.Fatal("created cache")
	}
	if got := AutoCollectLeftovers(root, t.TempDir(), time.Now()); got.Note == "" || got.Dir != "" {
		t.Fatal(got)
	}
}

func TestMaintenanceNestedBudget(t *testing.T) {
	root, tmp := t.TempDir(), t.TempDir()
	t.Setenv("POSE_MAINTENANCE_TREE_ENTRIES", "1")
	dir := mkLeftover(t, tmp, "pose-index-123", 0)
	if err := os.WriteFile(filepath.Join(dir, "second"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	round, err := BeginMaintenance(root)
	if err != nil || round == nil {
		t.Fatal(err)
	}
	defer round.Finish(&AutoCleanup{})
	scan, err := scanMaintenance(root, tmp, 72, time.Now().Add(96*time.Hour), round)
	if err != nil || round.report.Partial != "entries" || len(scan.Entries) != 0 {
		t.Fatalf("admitted incomplete tree: %v %+v %+v", err, round.report, scan.Entries)
	}
	manual, err := ScanLeftoversFor(root, tmp, 72, time.Now().Add(96*time.Hour))
	if err != nil || len(manual.Entries) != 1 || manual.Entries[0].Bytes != 14 {
		t.Fatal("manual census changed", err, manual)
	}
}

// One directory may hold more files than a round admits directories.
func TestMaintenanceCollectsALargeTree(t *testing.T) {
	root, tmp := t.TempDir(), t.TempDir()
	dir := mkLeftover(t, tmp, "pose-review-run-0000000041", 0)
	for i := range 300 {
		if err := os.WriteFile(filepath.Join(dir, strconv.Itoa(i)), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeOwnerFor(t, dir, func(o *StartLockOwner) {})
	if err := os.WriteFile(filepath.Join(dir, runtimeLockFile), nil, 0600); err != nil {
		t.Fatal(err)
	}
	round, err := BeginMaintenance(root)
	if err != nil || round == nil {
		t.Fatal(err)
	}
	result := CollectMaintenance(round, root, tmp, time.Now().Add(100*time.Hour), func(Leftover) (LeftoverRemoval, func(bool), error) { return LeftoverRemoval{}, func(bool) {}, nil })
	round.Finish(&result)
	if len(result.Removed) != 1 || LastMaintenance(root).Partial != "" {
		t.Fatal(result, LastMaintenance(root))
	}
}

func TestMaintenanceInvalidCursor(t *testing.T) {
	root := t.TempDir()
	dir, handle, err := OpenInstanceCache(root)
	if err != nil {
		t.Fatal(err)
	}
	handle.Close()
	if err := os.WriteFile(filepath.Join(dir, maintenanceState), []byte(`{"cursor":"not-a-digest"}`), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := BeginMaintenance(root)
	if r != nil {
		r.Finish(&AutoCleanup{})
	}
	if err == nil || r != nil {
		t.Fatal("malformed cursor accepted")
	}
}

func TestMaintenanceListingCeiling(t *testing.T) {
	root, tmp := t.TempDir(), t.TempDir()
	t.Setenv("POSE_MAINTENANCE_LISTING_ENTRIES", "2")
	mkLeftover(t, tmp, "pose-index-456", 0)
	mkLeftover(t, tmp, "pose-index-123", 0)
	r, err := BeginMaintenance(root)
	if err != nil || r == nil {
		t.Fatal(err)
	}
	defer r.Finish(&AutoCleanup{})
	entries, err := r.listTop(tmp)
	if err != nil || len(entries) != 2 || entries[0].Name() != "pose-index-123" {
		t.Fatal(entries, err)
	}
	if err := os.Mkdir(filepath.Join(tmp, "unrelated"), 0700); err != nil {
		t.Fatal(err)
	}
	cursor := maintenanceKey("pose-index-123")
	r.report.Cursor = cursor
	scan, err := scanMaintenance(root, tmp, 72, time.Now(), r)
	if err != nil || len(scan.Entries) != 0 || r.report.Partial != "entries" || r.report.Cursor != cursor {
		t.Fatal(scan, r.report, err)
	}
	manual, err := ScanLeftoversFor(root, tmp, 72, time.Now())
	if err != nil || len(manual.Entries) != 2 {
		t.Fatal(manual, err)
	}
	r.deadline = time.Now().Add(-time.Second)
	if entries, err := r.listTop(tmp); err != nil || entries != nil || r.report.Partial != "time" {
		t.Fatal(entries, r.report, err)
	}
}

func TestMaintenanceFreeSpace(t *testing.T) {
	var r MaintenanceRound
	r.recordSpace(100, 125, true)
	r.recordSpace(150, 100, true)
	if r.report.FreeDelta == nil || *r.report.FreeDelta != -25 {
		t.Fatal(r.report)
	}
	r.recordSpace(0, 0, false)
	r.recordSpace(1, 2, true)
	if r.report.FreeDelta != nil {
		t.Fatal("partial measurement reported")
	}
	root, tmp := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", tmp)
	dir := mkLeftover(t, tmp, "pose-review-run-0000000041", 100*time.Hour)
	writeOwnerFor(t, dir, func(o *StartLockOwner) {})
	if err := os.WriteFile(filepath.Join(dir, runtimeLockFile), nil, 0600); err != nil {
		t.Fatal(err)
	}
	round, err := BeginMaintenance(root)
	if err != nil || round == nil {
		t.Fatal(err)
	}
	result := CollectMaintenance(round, root, tmp, time.Now(), func(Leftover) (LeftoverRemoval, func(bool), error) { return LeftoverRemoval{}, func(bool) {}, nil })
	round.Finish(&result)
	last := LastMaintenance(root)
	_, available := FreeBytes(tmp)
	if len(result.Removed) != 1 || available != (last.FreeDelta != nil) || last.LogicalBytes != result.Freed {
		t.Fatal(result, last)
	}
}

func TestMaintenanceQueueCache(t *testing.T) {
	root := t.TempDir()
	r, err := BeginMaintenance(root)
	if err != nil || r == nil {
		t.Fatal(err)
	}
	defer r.Finish(&AutoCleanup{})
	now := time.Now().UTC()
	ledger := workLedger{1, map[string]workReservation{"old": {Agent: "one", Queue: "implementation", Since: now.Add(-time.Hour)}, "live": {Agent: "two", Queue: "review", Since: now}}}
	data, _ := json.Marshal(ledger)
	dir, name, err := openQueueDir(root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err := PublishIn(dir, name, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := r.compactWorkLedger(root); err != nil || r.report.ExpiredClaims != 1 {
		t.Fatal(err, r.report)
	}
	saved, _, err := readWorkLedger(root, now.Add(-time.Second))
	if err == nil {
		t.Fatal("future time not refused", saved)
	}
	raw, _, ok, err := ReadRegularIn(dir, name, nextReservationLimit)
	var kept workLedger
	if !ok || err != nil || json.Unmarshal(raw, &kept) != nil || len(kept.Members) != 1 || kept.Members["live"].Agent != "two" {
		t.Fatal(kept, err)
	}
}

func TestMaintenanceRecheck(t *testing.T) {
	for _, tc := range []string{"unchanged", "bytes", "entries", "time"} {
		t.Run(tc, func(t *testing.T) {
			root, dir := t.TempDir(), t.TempDir()
			path := mkLeftover(t, dir, "pose-index-123", 96*time.Hour)
			round := &MaintenanceRound{entries: 1, treeLimit: 1, remaining: 10, listingLimit: 4, deadline: time.Now().Add(time.Minute)}
			scan, err := scanMaintenance(root, dir, 72, time.Now(), round)
			if err != nil || len(scan.Entries) != 1 {
				t.Fatal(scan, err)
			}
			e := scan.Entries[0]
			if e.Decision != LeftoverCollect || !round.Reserve(e.Bytes) {
				t.Fatal(e)
			}
			switch tc {
			case "bytes":
				f := filepath.Join(path, "output.txt")
				if err := os.WriteFile(f, []byte("01234567890"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(f, e.scannedChange, e.scannedChange); err != nil {
					t.Fatal(err)
				}
			case "entries":
				if err := os.WriteFile(filepath.Join(path, "more"), nil, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chtimes(path, e.scanned.ModTime(), e.scanned.ModTime()); err != nil {
					t.Fatal(err)
				}
			case "time":
				round.deadline = time.Time{}
			}
			err = removeScannedLeftover(dir, e, LeftoverRemoval{}, round)
			_, statErr := os.Stat(path)
			if tc == "unchanged" {
				if err != nil || !os.IsNotExist(statErr) {
					t.Fatal(err, statErr)
				}
				return
			}
			if err == nil || statErr != nil || round.report.Partial != tc {
				t.Fatal(err, statErr, round.report)
			}
		})
	}
}

func TestMaintenanceDiagnosticShared(t *testing.T) {
	root := t.TempDir()
	r, err := BeginMaintenance(root)
	if err != nil || r == nil {
		t.Fatal(err)
	}
	if err := r.cache.WriteFile(maintenanceState, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := r.cache.Link(maintenanceState, "session"); err != nil {
		t.Fatal(err)
	}
	var result AutoCleanup
	r.Finish(&result)
	if result.Note == "" {
		t.Fatal("silent replacement")
	}
	raw, err := os.ReadFile(InstancePath(root, "cache/"+maintenanceState))
	if err != nil || string(raw) != "{}" {
		t.Fatal("changed shared diagnostic", err)
	}
}

// A read that never returns does not hold the command past the round's limit,
// and removes nothing if it returns later (spec pose-storage-housekeeping R2).
func TestMaintenanceBlockedScan(t *testing.T) {
	root, tmp := t.TempDir(), t.TempDir()
	t.Setenv("POSE_MAINTENANCE_MS", "50")
	dir := mkLeftover(t, tmp, "pose-index-123", 200*time.Hour)
	returned := make(chan struct{})
	release := make(chan struct{})
	beforeMaintenanceScan = func() { <-release; close(returned) }
	defer func() { beforeMaintenanceScan = nil }()
	round, err := BeginMaintenance(root)
	if err != nil || round == nil {
		t.Fatal(err)
	}
	began := time.Now()
	result := CollectMaintenance(round, root, tmp, time.Now(), func(Leftover) (LeftoverRemoval, func(bool), error) { return LeftoverRemoval{}, func(bool) {}, nil })
	took := time.Since(began)
	round.Finish(&result)
	close(release)
	<-returned
	if took > 10*time.Second || len(result.Removed) != 0 || result.Note == "" || LastMaintenance(root).Partial != "time" {
		t.Fatal(took, result)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
	// The lock went with the round: the next one starts.
	beforeMaintenanceScan = nil
	next, err := BeginMaintenance(root)
	if err != nil || next == nil {
		t.Fatal(err)
	}
	next.Finish(&AutoCleanup{})
}

// Space is what the removal frees: a file another name still holds frees none,
// and one unknown size leaves the round without a figure.
func TestMaintenanceReleasedBytes(t *testing.T) {
	root, tmp := t.TempDir(), t.TempDir()
	dir := mkLeftover(t, tmp, "pose-review-run-0000000041", 100*time.Hour)
	writeOwnerFor(t, dir, func(o *StartLockOwner) {})
	big := filepath.Join(dir, "big")
	if err := os.WriteFile(big, make([]byte, 1<<20), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, runtimeLockFile), nil, 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(big)
	if err != nil {
		t.Fatal(err)
	}
	if _, known := releasedBlocks(info); !known {
		t.Skip("the platform does not say what a file occupies")
	}
	if err := os.Link(big, filepath.Join(tmp, "held")); err != nil {
		t.Skip(err)
	}
	round, err := BeginMaintenance(root)
	if err != nil || round == nil {
		t.Fatal(err)
	}
	result := CollectMaintenance(round, root, tmp, time.Now(), func(Leftover) (LeftoverRemoval, func(bool), error) { return LeftoverRemoval{}, func(bool) {}, nil })
	round.Finish(&result)
	last := LastMaintenance(root)
	if len(result.Removed) != 1 || last.LogicalBytes < 1<<20 || last.Allocated == nil || *last.Allocated >= 1<<20 {
		t.Fatal(result, last, last.Allocated)
	}
	var r MaintenanceRound
	known := int64(8)
	r.recordReleased(Leftover{allocated: &known})
	r.recordReleased(Leftover{})
	r.recordReleased(Leftover{allocated: &known})
	if r.report.Allocated != nil {
		t.Fatal("a partial figure was reported", *r.report.Allocated)
	}
}
