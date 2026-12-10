//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Batch round 21, AJ301 and AS309: the activity locks lock only a regular
// file, opened without following a link and without blocking.
func TestTheActivityLockTakesOnlyARegularFile(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "fifo.lock")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skip(err)
	}
	done := make(chan error, 1)
	go func() {
		release, err := lockActivityFile(fifo)
		if release != nil {
			release()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("AJ301: a FIFO was taken as the activity lock")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("AJ301: the activity lock stalled on a FIFO")
	}
	target := filepath.Join(dir, "elsewhere")
	os.WriteFile(target, nil, 0o600)
	link := filepath.Join(dir, "link.lock")
	os.Symlink(target, link)
	if release, err := lockActivityFile(link); err == nil {
		release()
		t.Fatal("AS309: the activity lock followed a link")
	}
	release, err := lockActivityFile(filepath.Join(dir, "plain.lock"))
	if err != nil {
		t.Fatalf("a regular lock was refused: %v", err)
	}
	release()
}

// Batch round 21, AJ302: an overgrown generation is set aside, not promoted
// to the older one, so the events recorded after it are still read.
func TestAnOvergrownJournalIsSetAsideNotPromoted(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, activityJournalName)
	if err := os.WriteFile(path, make([]byte, activityReadMaxBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	line := []byte(`{"schema":"` + ActivitySchema + `","event_id":"e1","occurred_at":"2026-12-09T00:00:00Z","kind":"spec.started"}` + "\n")
	if err := appendActivityLine(path, line); err != nil {
		t.Fatal(err)
	}
	events, err := readActivityContext(t.Context(), dir, ActivityFilter{})
	if err != nil || len(events) != 1 || events[0].EventID != "e1" {
		t.Fatalf("AJ302: the event after an overgrown generation is not read: %v %v", events, err)
	}
	if _, err := os.Stat(path + ".overgrown"); err != nil {
		t.Fatalf("AJ302: the overgrown generation was not kept aside: %v", err)
	}
}

// Batch round 22, AJ4Tail: a tail a partial append left does not swallow
// the next record.
func TestAPartialTailDoesNotSwallowTheNextRecord(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, activityJournalName)
	if err := os.WriteFile(path, []byte(`{"schema":"partial`), 0o600); err != nil {
		t.Fatal(err)
	}
	line := []byte(`{"schema":"` + ActivitySchema + `","event_id":"e1","occurred_at":"2026-12-09T00:00:00Z","kind":"spec.started"}` + "\n")
	if err := appendActivityLine(path, line); err != nil {
		t.Fatal(err)
	}
	events, err := readActivityContext(t.Context(), dir, ActivityFilter{})
	if err != nil || len(events) != 1 {
		t.Fatalf("AJ4Tail: the record after a partial tail was lost: %v %v", events, err)
	}
}
