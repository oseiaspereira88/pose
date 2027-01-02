package pose

import (
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/delegation"
)

// Batch round 15, codex-limit-reset N8: a clock with an offset or a zone is
// not read as a local time.
func TestARetryClockWithAZoneIsRefused(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	for _, text := range []string{"try again at 12:06 PM+02:00.", "try again at 12:06 PM UTC", "try again at 12:06 PM -0500", "try again at 12:06 PM PST"} {
		if at, ok := delegation.RetryAtFromText(text, now); ok {
			t.Errorf("%q read as %v", text, at)
		}
	}
	if _, ok := delegation.RetryAtFromText("try again at 12:06 PM.", now); !ok {
		t.Error("a plain local clock was refused")
	}
}
