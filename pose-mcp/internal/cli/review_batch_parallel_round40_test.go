package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 40, runs N151: a dispatcher whose PID a dead, unconfirmed
// shim's record still names is refused, and that record stands.
func TestADispatcherIsNotRegisteredOverADeadShimsHold(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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

// Batch round 40, runs N157: the signal's error claims the children
// stopped only when the stop confirmed it.
func TestOnlyAConfirmedStopSaysTheChildrenStopped(t *testing.T) {
	t.Parallel()
	if strings.Contains(errBatchSignalled.Error(), "were stopped") {
		t.Fatalf("N157: the bare signal error claims the children stopped: %v", errBatchSignalled)
	}
	if !errors.Is(errBatchStoppedCleanly, errBatchSignalled) || !strings.Contains(errBatchStoppedCleanly.Error(), "were stopped") {
		t.Fatalf("N157: the confirmed stop: %v", errBatchStoppedCleanly)
	}
}

// Batch round 40, runs N159: an ended review process whose record cannot
// be removed keeps its dispatch's slot unresolved, said.
func TestARecordThatCannotGoKeepsTheSlotUnresolved(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root removes from a read-only directory")
	}
	dir := filepath.Join(t.TempDir(), "children")
	shim := false
	raw, _ := json.Marshal(batchChildRecord{PID: 999999, Start: "gone", Parent: 4242, Shim: &shim})
	os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, "999999.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	os.Chmod(dir, 0o500)
	defer os.Chmod(dir, 0o755)
	r := &batchChildRegistry{dir: dir}
	err := r.awaitLeftProcesses(4242)
	if err == nil || !strings.Contains(err.Error(), "cannot be removed") || !r.hasUnresolved() {
		t.Fatalf("N159: a record that stayed freed the slot: %v", err)
	}
}

// Batch round 41, runs N167: a record under another PID's name never
// retires, by its embedded PID, the record that PID's name holds.
func TestAMisnamedRecordRetiresNoOtherHold(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	shim, plain := true, false
	hold, _ := json.Marshal(batchChildRecord{PID: 999999, Start: "gone", Parent: 4242, Shim: &shim})
	copyRaw, _ := json.Marshal(batchChildRecord{PID: 999999, Start: "gone", Parent: 4242, Shim: &plain})
	if err := os.WriteFile(filepath.Join(dir, "999999.json"), hold, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "111.json"), copyRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	r := &batchChildRegistry{dir: dir}
	if err := r.awaitLeftProcesses(4242); err == nil || !r.hasUnresolved() {
		t.Fatalf("N167: the misnamed record was accepted: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "999999.json")); err != nil || string(got) != string(hold) {
		t.Fatalf("N167: the unconfirmed shim's hold was retired: %v", err)
	}
}
