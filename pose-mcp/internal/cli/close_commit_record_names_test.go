package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 27, N805: a path under a review ledger is a record only with
// a name its producer writes.
func TestOnlyProducerNamedPathsAreReviewRecords(t *testing.T) {
	root := t.TempDir()
	for path, want := range map[string]bool{
		".pose/review-runs/rrn-0123456789abcdef.json":                                                                            true,
		".pose/review-runs/rrn-0123456789abcdef.events.ndjson":                                                                   true,
		".pose/review-run-proofs/rrn-0123456789abcdef/rrp-abababababababababababababababababababababababababababababababab.json": true,
		".pose/review-attempts/0043a8b2399d14a25a113f07/000002.result.json":                                                      true,
		".pose/review-triage/some-spec/rrn-0123456789abcdef.json":                                                                true,
		".pose/review-run-proofs/rrn-0123456789abcdef/witness.txt":                                                               false,
		".pose/review-runs/notes.md":                                                                                             false,
		".pose/review-bundles/rvb-00ff.json.bak":                                                                                 false,
	} {
		if got := isReviewRecordPath(root, path); got != want {
			t.Errorf("N805: %s is a record: %v, want %v", path, got, want)
		}
	}
}

// Batch round 28, Close9RecordAdmission: a producer-named path is a record
// only when the file meets the record contract: regular, not empty, one JSON
// object, holding the identifier its name gives.
func TestARecordFileMeetsTheRecordContract(t *testing.T) {
	root := t.TempDir()
	rel := ".pose/review-bundles/rvb-0123456789abcdef.json"
	write := func(content string) {
		t.Helper()
		writeCloseoutCLIFile(t, root, rel, content)
	}
	for content, want := range map[string]bool{
		`{"bundle_id":"rvb-0123456789abcdef"}`: true,
		`{"bundle_id":"rvb-ffffffffffffffff"}`: false,
		`{}`:                                   false,
		`not json`:                             false,
		``:                                     false,
	} {
		write(content)
		if got := isReviewRecordFile(root, rel); got != want {
			t.Errorf("Close9RecordAdmission: %q is a record: %v, want %v", content, got, want)
		}
	}
	link := ".pose/review-bundles/rvb-1111111111111111.json"
	if err := os.Symlink(filepath.Join(root, rel), filepath.Join(root, link)); err != nil {
		t.Fatal(err)
	}
	if isReviewRecordFile(root, link) {
		t.Error("Close9RecordAdmission: a symlink is a record")
	}
}
