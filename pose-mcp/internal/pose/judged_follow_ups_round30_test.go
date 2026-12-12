package pose

import "testing"

// Batch round 30, N8Worker, N8Missing and N8Empty: a coordinated verb after
// a comma is no deferral, "this follow-up waits because" is one, and a
// reason clause with no words is none even when the next sentence has some.
func TestAJudgedReasonIsTheItemsOwnClause(t *testing.T) {
	body := "## 7. Final Report\n\n### Follow-ups\n" +
		"- [open] Verify the worker acquires a lease, waits for a signal, then exits\n" +
		"- [open] Repair cache. This follow-up waits because the schema is frozen\n" +
		"- [open] Fix retries: waits because. See issue 23.\n" +
		"- [open] Bound the lock, it waits because it is held for milliseconds\n"
	got := ParseJudgedFollowUps(body)
	want := []string{"Repair cache. This follow-up waits because the schema is frozen", "Bound the lock, it waits because it is held for milliseconds"}
	if len(got) != len(want) {
		t.Fatalf("read %+v", got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Fatalf("follow-up %d is %q, want %q", i, got[i].Text, want[i])
		}
	}
}
