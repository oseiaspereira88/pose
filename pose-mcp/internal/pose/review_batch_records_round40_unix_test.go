//go:build unix

package pose

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Batch round 40, runs N158: a FIFO put where a hold stands blocks neither
// the publication that finds it nor a release.
func TestAFIFOHoldBlocksNeitherPublicationNorRelease(t *testing.T) {
	dir := t.TempDir()
	if err := unix.Mkfifo(filepath.Join(dir, "4242.json"), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(batchHoldRecord{PID: 4242, Start: "S2"})
	done := make(chan error, 2)
	go func() { done <- publishBatchHold(dir, 4242, "S2", raw) }()
	go func() { done <- RemoveBatchRecordOf(dir, 4242, "S1", true) }()
	for i := 0; i < 2; i++ {
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("N158: a FIFO read as a record")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("N158: a FIFO hold blocked")
		}
	}
}
