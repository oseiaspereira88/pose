package pose

import (
	"fmt"
	"strings"
	"testing"
)

// Batch round 26, R8Capacity: the writer never takes the journal past what a
// reader enumerates, and the reader refuses an oversized listing.
func TestTheJournalStaysWithinTheReadersCeiling(t *testing.T) {
	orig := relocationJournalMaxEntries
	t.Cleanup(func() { relocationJournalMaxEntries = orig })
	relocationJournalMaxEntries = 4
	root := relocationRepo(t)
	store := Store{Root: root}
	recorded := 0
	var last error
	for i := range 6 {
		writeRelocated(t, root, fmt.Sprintf("new/%d.transcript", i), "bytes")
		if _, err := Evidence(store).RecordRelocation(fmt.Sprintf("old/%d.transcript", i), fmt.Sprintf("new/%d.transcript", i), "archive"); err != nil {
			last = err
			break
		}
		recorded++
	}
	if last == nil || !strings.Contains(last.Error(), "at its ceiling") {
		t.Fatalf("the writer passed the ceiling after %d entries: %v", recorded, last)
	}
	if entries, err := Evidence(store).ReadRelocations(); err != nil || len(entries) != recorded {
		t.Fatalf("the journal the writer left cannot be read: %d %v", len(entries), err)
	}
	relocationJournalMaxEntries = recorded - 1
	if _, err := Evidence(store).ReadRelocations(); err == nil || !strings.Contains(err.Error(), "more than") {
		t.Fatalf("an oversized journal was read: %v", err)
	}
}
