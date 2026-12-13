package pose

import (
	"strings"
	"testing"
	"time"
)

// Batch round 31, N9Parenthesis and N9Subject: a parenthesis or a comma
// before the marker admits the item's own verb, so only a named subject
// makes a reason there; and the determiner of a lowercase Portuguese
// subject is found before its noun, not inside it.
func TestAJudgedReasonNamesTheFollowUp(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Verify worker startup (waits for a lease before starting)\n" +
		"- [open] Verify the worker connects, waits because the queue is empty, then exits\n" +
		"- [open] Corrigir cache: o follow-up espera porque a API vai mudar\n" +
		"- [open] Tune the pool (this waits for the load test)\n"
	got := ParseJudgedFollowUps(body)
	want := []string{"Corrigir cache: o follow-up espera porque a API vai mudar", "Tune the pool (this waits for the load test)"}
	if len(got) != len(want) {
		t.Fatalf("read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}

// Batch round 32, N10Marker: an empty marker before a complete reason does
// not discard the item.
func TestAnEmptyMarkerBeforeAReasonKeepsTheItem(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Repair cache: waits because. This follow-up waits for the schema release.\n"
	if got := ParseJudgedFollowUps(body); len(got) != 1 {
		t.Fatalf("N10Marker: the complete reason was discarded: %+v", got)
	}
}

// Batch round 32, N10Cost: a long run of rejected markers is read in time
// linear in the text, not field by field to its start for each marker.
func TestRejectedMarkersDoNotRescanTheText(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n- [open] " + strings.Repeat("worker waits for x ", 20000) + "\n"
	start := time.Now()
	ParseJudgedFollowUps(body)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("N10Cost: 20000 rejected markers took %s", elapsed)
	}
	if got := lastFields("a b  c\t", 2); len(got) != 2 || got[0] != "b" || got[1] != "c" {
		t.Fatalf("lastFields: %q", got)
	}
}
