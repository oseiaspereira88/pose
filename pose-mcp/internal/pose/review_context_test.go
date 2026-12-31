package pose

import (
	"context"
	"testing"
	"time"
)

func TestReviewContextClockAndInventoryLifetime(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	original, first := reviewOperation(WithReviewInventory(atReviewTime(ProjectRead{Root: t.TempDir()}, now)), proofWalk{})
	original.capture.policy.onVerify = func(string) {}
	child, nested := reviewOperation(original, first)
	if first.reuse == nil || nested.reuse != first.reuse || child.capture.policy.at != original.capture.policy.at {
		t.Fatal("nested verification lost the shared traversal or clock")
	}
	later, next := reviewOperation(atReviewTime(child, now.Add(time.Hour)), proofWalk{})
	if later.capture.policy.onVerify == nil {
		t.Fatal("changing the evaluation time lost the verification observer")
	}
	if next.reuse == nested.reuse || !later.capture.policy.at.Equal(now.Add(time.Hour)) || !original.capture.policy.at.Equal(now) {
		t.Fatal("changing the evaluation time reused a traversal or changed its parent")
	}
	if original.capture.inventory == nil || later.capture.inventory != original.capture.inventory {
		t.Fatal("clock change reset the inventory allowance")
	}
}

func TestHistoryScanOwnsKeyedCache(t *testing.T) {
	t.Parallel()
	s := ProjectRead{Root: t.TempDir()}
	runs := ReviewRuns(s)
	first := runs.historyScan()
	nested := first.withInventory()
	second := runs.historyScan()
	if first.evidence.keyedScan == nil || first.evidence.keyedScan != nested.evidence.keyedScan || first.transcripts.inventory != nested.transcripts.inventory {
		t.Fatal("nested reads must share the history cache and allowance")
	}
	if second.evidence.keyedScan == first.evidence.keyedScan || second.transcripts.inventory == first.transcripts.inventory || runs.evidence.keyedScan != nil || Evidence(s).keyedScan != nil {
		t.Fatal("history state escaped its scan")
	}
}

func TestBatchHeadIsLocalToDispatchPlan(t *testing.T) {
	t.Parallel()
	planner := DispatchPlans(ProjectRead{Root: t.TempDir()})
	batch := planner.WithBatchHead(context.Background(), "selected")
	bound := batch.begin(batch.batchHead)
	if planner.batchHead != nil || bound.batchHead == nil || bound.batchHead.commit != "selected" || planner.begin(nil).batchHead != nil {
		t.Fatal("batch selection lost or leaked into independent dispatch")
	}
}
