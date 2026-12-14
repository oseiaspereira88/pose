package pose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeTestBatchRecord(t *testing.T, dir string, pid int, start string, shim bool) string {
	t.Helper()
	raw, _ := json.Marshal(batchHoldRecord{PID: pid, Start: start, Shim: shim})
	path := filepath.Join(dir, "4242.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// Batch round 40, runs N151: another life's record is never replaced.
func TestAnotherLifesRecordIsNotReplaced(t *testing.T) {
	dir := t.TempDir()
	path := writeTestBatchRecord(t, dir, 4242, "S1", true)
	raw, _ := json.Marshal(batchHoldRecord{PID: 4242, Start: "S2"})
	if err := PublishBatchRecord(dir, 4242, "S2", raw); err == nil || !strings.Contains(err.Error(), "another life") {
		t.Fatalf("N151: a reused pid replaced a standing record: %v", err)
	}
	if batchHoldStart(path) != "S1" {
		t.Fatal("N151: the earlier life's record was lost")
	}
	if err := PublishBatchRecord(dir, 4242, "", raw); err == nil {
		t.Fatal("N151: a record with no start replaced one")
	}
	same, _ := json.Marshal(batchHoldRecord{PID: 4242, Start: "S1", Shim: true})
	if err := PublishBatchRecord(dir, 4242, "S1", same); err != nil {
		t.Fatalf("the same life could not rewrite its record: %v", err)
	}
}

// Batch round 40, runs N152: a removal takes only the life it judged.
func TestARemovalTakesOnlyTheLifeItJudged(t *testing.T) {
	dir := t.TempDir()
	path := writeTestBatchRecord(t, dir, 4242, "S2", false)
	if err := os.WriteFile(filepath.Join(dir, BatchShimCleanedName(4242)), []byte("cleaned start=S2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RemoveBatchRecordOf(dir, 4242, "S1", true); err != nil {
		t.Fatal(err)
	}
	if batchHoldStart(path) != "S2" || !BatchShimCleanedFor(dir, 4242, "S2") {
		t.Fatal("N152: an earlier life's removal took the later life's record or confirmation")
	}
	if err := RemoveBatchRecordOf(dir, 4242, "S2", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("the judged life's record stayed")
	}
	if BatchShimCleanedFor(dir, 4242, "S2") {
		t.Fatal("the judged life's confirmation stayed")
	}
}

// Batch round 40, runs N152: publication, retirement and removal wait for
// the record lock.
func TestTheRecordsWaitForTheirLock(t *testing.T) {
	dir := t.TempDir()
	unlock, err := LockBatchRecords(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	saved := batchRecordsLockWait
	batchRecordsLockWait = 50 * time.Millisecond
	t.Cleanup(func() { batchRecordsLockWait = saved })
	raw, _ := json.Marshal(batchHoldRecord{PID: 4242, Start: "S1"})
	if err := PublishBatchRecord(dir, 4242, "S1", raw); err == nil {
		t.Fatal("N152: a publication went on under another holder's lock")
	}
	if err := RemoveBatchRecordOf(dir, 4242, "S1", false); err == nil {
		t.Fatal("N152: a removal went on under another holder's lock")
	}
	if err := publishBatchHold(dir, 4242, "S1", raw); err == nil {
		t.Fatal("N152: a hold went on under another holder's lock")
	}
}

// Batch round 40, runs N153: what the writer accepts, the reader reads.
func TestTheRecordBoundIsTheSameForWriterAndReader(t *testing.T) {
	dir := t.TempDir()
	big := make([]byte, BatchChildRecordMaxBytes+1)
	if err := PublishBatchRecord(dir, 4242, "S1", big); err == nil {
		t.Fatal("N153: a record over the bound was written")
	}
	type desc struct {
		PID   int    `json:"pid"`
		Start string `json:"start"`
	}
	rec := struct {
		PID         int    `json:"pid"`
		Start       string `json:"start"`
		Descendants []desc `json:"descendants"`
	}{PID: 4242, Start: "S1"}
	for i := 0; i < 600; i++ {
		rec.Descendants = append(rec.Descendants, desc{PID: 10000 + i, Start: "1234567"})
	}
	raw, _ := json.Marshal(rec)
	if len(raw) <= 16<<10 {
		t.Fatalf("the fixture is %d bytes, under the old bound", len(raw))
	}
	if err := PublishBatchRecord(dir, 4242, "S1", raw); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadBatchRecord(filepath.Join(dir, "4242.json")); err != nil {
		t.Fatalf("N153: the reader refused what the writer published: %v", err)
	}
}
