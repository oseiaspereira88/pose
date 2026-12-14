package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 40, runs N151: a dispatcher whose PID a dead, unconfirmed
// shim's record still names is refused, and that record stands.
func TestADispatcherIsNotRegisteredOverADeadShimsHold(t *testing.T) {
	dir := t.TempDir()
	shim := true
	raw, _ := json.Marshal(batchChildRecord{PID: 4242, Start: "S1", Parent: 7, Shim: &shim})
	path := filepath.Join(dir, "4242.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	err := writeBatchChildRecordOf(dir, processHandle{pid: 4242, start: "S2"})
	if err == nil || !strings.Contains(err.Error(), "another life") {
		t.Fatalf("N151: the dispatcher was registered over the hold: %v", err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != string(raw) {
		t.Fatalf("N151: the shim's hold changed: %s", got)
	}
}

// Batch round 40, runs N153: a killed child with a large tree keeps a
// record the next listing reads, and removes once its tree ended.
func TestALargeTreesRecordIsReadBack(t *testing.T) {
	dir := t.TempDir()
	rec := batchChildRecord{PID: 4242, Start: "gone"}
	for i := 0; i < 600; i++ {
		rec.Descendants = append(rec.Descendants, batchChildRecord{PID: 90000 + i, Start: "1234567"})
	}
	if err := writeBatchChildRecordValue(dir, rec); err != nil {
		t.Fatal(err)
	}
	live, _, err := liveBatchChildrenOnce(dir)
	if err != nil || len(live) != 0 {
		t.Fatalf("N153: %v %v", live, err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "4242.json")); !os.IsNotExist(err) {
		t.Fatal("N153: the ended tree's record stayed")
	}
}
