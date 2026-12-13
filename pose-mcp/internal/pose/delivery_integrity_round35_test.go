package pose

import (
	"strings"
	"testing"
)

// Batch round 35, relocation Space17: a directory moved into its own
// subdirectory grows the path at every hop; the hops stop at the path
// bound and the hop bound, never retaining every expansion.
func TestInheritedHopsAreBounded(t *testing.T) {
	entries := []RelocationEntry{{Kind: "directory", From: "a", To: "a/sub"}}
	for range 200 {
		entries = append(entries, RelocationEntry{Kind: "directory", From: "x", To: "y"})
	}
	file := RelocationEntry{From: "f", To: "a/file"}
	stops := inheritedStops(entries, file)
	if len(stops) > relocationMaxHops {
		t.Fatalf("Space17: %d hops kept past the hop bound", len(stops))
	}
	total := 0
	for _, s := range stops {
		total += len(s)
		if len(s) > relocationStopMaxBytes {
			t.Fatalf("Space17: a hop past the path bound: %d bytes", len(s))
		}
	}
	if !strings.HasPrefix(stops[0], "a/sub/") {
		t.Fatalf("the first hop is wrong: %q", stops[0])
	}
	if total > relocationMaxHops*relocationStopMaxBytes {
		t.Fatalf("Space17: %d bytes retained", total)
	}
}
