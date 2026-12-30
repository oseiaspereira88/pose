package delegation

import (
	"testing"
	"time"
)

func TestContinuationBudgetAcrossAgents(t *testing.T) {
	t.Parallel()
	a := AttemptRun{AttemptID: "one", Adapter: "a", StartedAt: "2026-01-01T00:00:00Z", EndedAt: "2026-01-01T00:01:00Z"}
	b := a
	b.Adapter = "b"
	b.Continues = true
	read := func(r AttemptRun) AttemptRun { return r }
	limits := func(agent string) (Limits, bool) { return Limits{2, "5m"}, agent == "a" }
	runs := []AttemptRun{{AttemptID: "other"}, a, {AttemptID: "one", SupersededBy: "new"}, b}
	n, spent, max, total, err := ContinuationBudget(runs, "one", read, limits)
	if err != nil || n != 1 || spent != 2*time.Minute || max != 2 || total != 5*time.Minute {
		t.Fatal(n, spent, max, total, err)
	}
	bad := b
	bad.EndedAt = "invalid"
	for _, history := range [][]AttemptRun{{b}, {a, bad}, {{AttemptID: "one", Adapter: "unknown", StartedAt: a.StartedAt, EndedAt: a.EndedAt}}} {
		if _, _, _, _, err := ContinuationBudget(history, "one", read, limits); err == nil {
			t.Fatalf("accepted %v", history)
		}
	}
}
