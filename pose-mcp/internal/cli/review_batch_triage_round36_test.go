package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// Batch round 36, triage Json18: a missing --reason value under --json is
// refused with the JSON error document, not text usage alone.
func TestAMissingReasonValueKeepsTheJSONContract(t *testing.T) {
	t.Parallel()
	var out, errOut strings.Builder
	code := cmdReviewBatchTriage(t.TempDir(), []string{"a", "N1", "wait", "--json", "--reason"}, &out, &errOut)
	var doc map[string]any
	if code != 2 || json.Unmarshal([]byte(out.String()), &doc) != nil {
		t.Fatalf("Json18: no JSON error document: %d %q %q", code, out.String(), errOut.String())
	}
}
