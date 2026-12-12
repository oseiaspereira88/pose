package pose

import "testing"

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
