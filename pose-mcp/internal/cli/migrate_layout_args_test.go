package cli

import "testing"

// Batch round 26, N9Args: an empty --plan-digest is refused, alone, repeated
// or on a preview.
func TestAnEmptyPlanDigestIsRefused(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{
		{"migrate", "layout", "--apply", "--plan-digest", ""},
		{"migrate", "layout", "--apply", "--plan-digest", "", "--plan-digest", "sha256:x"},
		{"migrate", "layout", "--dry-run", "--plan-digest", ""},
	} {
		if code, _, _ := runPoseSplit(t, root, args...); code != 2 {
			t.Fatalf("%q was not refused as usage: %d", args, code)
		}
	}
}
