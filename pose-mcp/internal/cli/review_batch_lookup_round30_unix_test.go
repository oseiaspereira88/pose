//go:build unix

package cli

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Batch round 30, N6: the open-batch lookup looks at every record: one that
// does not read, or a FIFO, hides no open batch after it and stalls nothing.
func TestTheOpenBatchLookupSeesPastABadRecord(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	dir, err := batchGitDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "00000000T000000-aaaaaaaa.json"), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "00000000T000000-bbbbbbbb.json"), 0o600); err != nil {
		t.Skipf("no FIFO here: %v", err)
	}
	if err := saveBatch(root, &reviewBatch{Schema: reviewBatchSchema, ID: "20261212T000000-cccccccc", State: "open"}); err != nil {
		t.Fatal(err)
	}
	type found struct {
		b   *reviewBatch
		err error
	}
	done := make(chan found, 1)
	go func() { b, err := loadOpenBatch(root); done <- found{b, err} }()
	select {
	case got := <-done:
		if got.err != nil || got.b == nil || got.b.ID != "20261212T000000-cccccccc" {
			t.Fatalf("N6: the open batch after a bad record was not found: %+v %v", got.b, got.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("N6: a FIFO record stalled the lookup")
	}
	if err := os.Remove(filepath.Join(dir, "20261212T000000-cccccccc.json")); err != nil {
		t.Fatal(err)
	}
	if b, err := loadOpenBatch(root); b != nil || err == nil {
		t.Fatalf("N6: with no open batch the bad record is not reported: %+v %v", b, err)
	}
}
