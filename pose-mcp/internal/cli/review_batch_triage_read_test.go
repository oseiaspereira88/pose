package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 27, N902: a triage record is read as a bounded regular file,
// never through a link.
func TestATriageRecordIsReadAsABoundedRegularFile(t *testing.T) {
	t.Parallel()
	wt := t.TempDir()
	write := func(rel string, n int) {
		path := filepath.Join(wt, rel)
		if err := os.WriteFile(path, make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("ok.json", 10)
	if raw, err := readTriageRecord(wt, "ok.json"); err != nil || len(raw) != 10 {
		t.Fatalf("a regular record was not read: %d %v", len(raw), err)
	}
	write("big.json", triageRecordMaxBytes+1)
	if _, err := readTriageRecord(wt, "big.json"); err == nil {
		t.Fatal("N902: an oversized record was read")
	}
	if err := os.Symlink(filepath.Join(wt, "ok.json"), filepath.Join(wt, "link.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := readTriageRecord(wt, "link.json"); err == nil {
		t.Fatal("N902: a record was read through a link")
	}
}
