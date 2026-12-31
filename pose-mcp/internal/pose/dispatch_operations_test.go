package pose

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDispatchInventoryPerOperation(t *testing.T) {
	s := ProjectRead{Root: t.TempDir()}
	runner := DispatchRuns(s)
	first, second := runner.begin(), runner.begin()
	budget := first.runs.transcripts.inventory
	if budget == nil || second.runs.transcripts.inventory == budget {
		t.Fatal("standalone dispatches must each open a fresh inventory")
	}
	v := WithReviewInventory(s)
	run := DispatchRuns(v).begin()
	recovery := AttemptRecovery(v).begin()
	planner := DispatchPlans(v).begin(nil)
	for _, got := range []*reviewInventoryBudget{run.runs.transcripts.inventory, recovery.inventory, recovery.runs.transcripts.inventory, planner.runs.transcripts.inventory} {
		if got != v.capture.inventory {
			t.Fatal("nested operation lost its caller's allowance")
		}
	}
}

func TestDispatchCancellationPrecedesInventory(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (DispatchRunner{}).RunReviewDispatchContext(ctx, DispatchPlan{}, time.Now); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	planner := DispatchPlans(ProjectRead{Root: t.TempDir()}).WithBatchHead(ctx, "")
	if _, err := planner.PlanReviewDispatch("spec:alpha", "review", "", ""); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
