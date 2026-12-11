package cli

import "testing"

// Batch round 27, N805: a path under a review ledger is a record only with
// a name its producer writes.
func TestOnlyProducerNamedPathsAreReviewRecords(t *testing.T) {
	root := t.TempDir()
	for path, want := range map[string]bool{
		".pose/review-runs/rrn-0123456789abcdef.json":                       true,
		".pose/review-runs/rrn-0123456789abcdef.events.ndjson":              true,
		".pose/review-run-proofs/rrn-0123456789abcdef/rrp-00ff.json":        true,
		".pose/review-attempts/0043a8b2399d14a25a113f07/000002.result.json": true,
		".pose/review-triage/some-spec/rrn-0123456789abcdef.json":           true,
		".pose/review-run-proofs/rrn-0123456789abcdef/witness.txt":          false,
		".pose/review-runs/notes.md":                                        false,
		".pose/review-bundles/rvb-00ff.json.bak":                            false,
	} {
		if got := isReviewRecordPath(root, path); got != want {
			t.Errorf("N805: %s is a record: %v, want %v", path, got, want)
		}
	}
}
