package cli

import (
	"strings"
	"testing"
	"time"
)

// Batch round 26, ResetAdvice5: a member not started for the limit makes the
// next action wait for the reset, or --now.
func TestANotStartedMemberHoldsTheReset(t *testing.T) {
	t.Parallel()
	reset := time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)
	b := &reviewBatch{
		State:  "open",
		Groups: []reviewBatchGroup{{Name: "g", Members: []string{"a"}}},
		Scopes: []reviewBatchScope{{Slug: "a", State: batchNotStarted, ResetAt: reset}},
	}
	if got := batchNextAction(b); !strings.Contains(got, "limited until "+reset) || !strings.Contains(got, "--now") {
		t.Fatalf("the next action ignores the reset: %s", got)
	}
}
