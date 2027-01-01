package delegation

import (
	"testing"
	"time"
)

// Codex names the reset in local time; it becomes the interruption's reset.
func TestRetryAtIsReadFromTheVendorText(t *testing.T) {
	loc := time.FixedZone("BRT", -3*3600)
	now := time.Date(2026, 12, 6, 8, 33, 0, 0, loc)
	for text, want := range map[string]time.Time{
		"You've hit your usage limit. ... or try again at 12:06 PM.":           time.Date(2026, 12, 6, 12, 6, 0, 0, loc),
		"You've hit your usage limit. ... try again at 7:15 AM.":               time.Date(2026, 12, 7, 7, 15, 0, 0, loc),
		"You've hit your usage limit. ... try again at Dec 9th, 2026 3:00 PM.": time.Date(2026, 12, 9, 15, 0, 0, 0, loc),
	} {
		at, ok := RetryAtFromText(text, now)
		if !ok || !at.Equal(want) {
			t.Errorf("%q: %v %v, want %v", text, at, ok, want)
		}
	}
	if _, ok := RetryAtFromText("You've hit your usage limit.", now); ok {
		t.Error("a text without a time gave a reset")
	}
	if e := limitOrError("You've hit your usage limit. Try again at 12:06 PM.", ""); e.Kind != DelegationEventUsageLimit || e.ResetAt == "" {
		t.Errorf("the limit event carries no reset: %+v", e)
	}
}
