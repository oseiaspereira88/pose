package pose

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Batch round 28, Carry2Diagnosis: the reason a refused carry-over reports
// is bounded on a rune boundary.
func TestTheCarryRefusalReasonIsBounded(t *testing.T) {
	if got := boundedCarryReason("short"); got != "short" {
		t.Fatalf("a short reason was changed: %q", got)
	}
	long := strings.Repeat("é", carryReasonMaxBytes)
	got := boundedCarryReason(long)
	if len(got) > carryReasonMaxBytes+len("…") || !utf8.ValidString(got) || !strings.HasSuffix(got, "…") {
		t.Fatalf("Carry2Diagnosis: %d bytes, valid %v", len(got), utf8.ValidString(got))
	}
}
