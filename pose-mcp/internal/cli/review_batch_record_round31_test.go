package cli

import (
	"os"
	"strings"
	"testing"
)

// Batch round 31, Record: a batch record is never saved larger than it reads
// back, and an existing oversized one is named with how to set it aside.
func TestABatchRecordIsBoundedOnWrite(t *testing.T) {
	t.Parallel()
	root := newGitRepo(t)
	big := strings.Repeat("x", reviewBatchRecordMaxBytes)
	b := &reviewBatch{Schema: reviewBatchSchema, ID: "b1", State: "open", Scopes: []reviewBatchScope{{Slug: "a", Reason: big}}}
	if err := saveBatch(root, b); err == nil || !strings.Contains(err.Error(), "nothing was saved") {
		t.Fatalf("Record: an oversized record was saved: %v", err)
	}
	small := &reviewBatch{Schema: reviewBatchSchema, ID: "b1", State: "open"}
	if err := saveBatch(root, small); err != nil {
		t.Fatal(err)
	}
	dir, _ := batchGitDir(root)
	if err := os.WriteFile(batchRecordPath(dir, "b1"), []byte(`{"schema":1,"pad":"`+big+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadOpenBatch(root); err == nil || !strings.Contains(err.Error(), ".oversized") {
		t.Fatalf("Record: an oversized record was not named with its recovery: %v", err)
	}
}
