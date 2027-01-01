package pose

import (
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/delegation"
)

// Batch round 14 of pose-codex-limit-reset-is-read, N3 and N4: the reset is
// read only from a whole time token, in any meridiem case, never at hour 0,
// and a local time that is skipped or repeated by a clock change is resolved
// to a real instant, never coerced to another hour.
func TestTheResetClockIsReadExactly(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no tz database")
	}
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, ny)
	for _, c := range []struct {
		text string
		ok   bool
		want time.Time
	}{
		{"try again at 12:06 PM.", true, time.Date(2026, 12, 8, 12, 6, 0, 0, ny)},
		{"try again at 12:06 pm", true, time.Date(2026, 12, 8, 12, 6, 0, 0, ny)},
		{"try again at 9:30am", true, time.Date(2026, 12, 9, 9, 30, 0, 0, ny)},
		{"try again at Dec 9th, 2026 1:05 PM", true, time.Date(2026, 12, 9, 13, 5, 0, 0, ny)},
		{"try again at December 9, 2026 1:05 pm", true, time.Date(2026, 12, 9, 13, 5, 0, 0, ny)},
		{"try again at 12:06 PMish", false, time.Time{}},
		{"try again at 0:30 PM", false, time.Time{}},
		{"try again at 12:75 PM", false, time.Time{}},
	} {
		got, ok := delegation.RetryAtFromText(c.text, now)
		if ok != c.ok || (ok && !got.Equal(c.want)) {
			t.Errorf("%q: got %v %v, want %v %v", c.text, got, ok, c.want, c.ok)
		}
	}
	// Spring forward: 2:30 AM does not exist on 2027-03-14 in New York.
	before := time.Date(2027, 3, 14, 0, 0, 0, 0, ny)
	if got, ok := delegation.RetryAtFromText("try again at Mar 14, 2027 2:30 AM", before); ok {
		t.Fatalf("a nonexistent dated time was coerced to %v", got)
	}
	if got, ok := delegation.RetryAtFromText("try again at 2:30 AM", before); !ok || got.Day() != 15 || got.Hour() != 2 || got.Minute() != 30 {
		t.Fatalf("a nonexistent bare time is not the next real one: %v %v", got, ok)
	}
	// Fall back: 1:30 AM occurs twice on 2026-11-01; after the first, the
	// second is the next occurrence, the same day.
	first := time.Date(2026, 11, 1, 1, 30, 0, 0, ny)
	occurrences := delegation.LocalOccurrences(2026, 11, 1, 1, 30, ny)
	if len(occurrences) != 2 {
		t.Fatalf("a repeated time has %d occurrences", len(occurrences))
	}
	after := occurrences[0].Add(time.Minute)
	got, ok := delegation.RetryAtFromText("try again at 1:30 AM", after)
	if !ok || !got.Equal(occurrences[1]) {
		t.Fatalf("the second occurrence of a repeated time was skipped: %v %v (first %v)", got, ok, first)
	}
}
