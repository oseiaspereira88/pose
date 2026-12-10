package pose

import (
	"math"
	"testing"
	"time"
)

// Batch round 24, N9-Range: a reset outside RFC 3339's years is dropped.
func TestAnOutOfRangeResetIsDropped(t *testing.T) {
	for _, v := range []any{1e18, math.Inf(1), math.NaN(), -1.0, 0.0, "1"} {
		if got := unixInstant(v); got != "" {
			t.Fatalf("%v gave %q", v, got)
		}
	}
	got := unixInstant(1767225600.0)
	if _, err := time.Parse(time.RFC3339, got); err != nil {
		t.Fatalf("an in-range reset is not RFC 3339: %q", got)
	}
}
