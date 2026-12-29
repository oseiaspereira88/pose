package pose

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// Spec pose-residuals-after-2026-11-28 R2: the resume races (origin
// pose-review-resume-residuals).

// resumableWithOther is resumableRunFixture whose policy also declares an
// agent a handoff can go to.
func resumableWithOther(t *testing.T) runProvenanceFixture {
	t.Helper()
	fixtureExtraReviewers = map[string]ReviewerAdapter{"other": {Executor: "agent:other-reviewer", Command: []string{"sh", "-c", "cat >/dev/null; echo decision: approved"}, Vendor: "google", Model: "other-model"}}
	defer func() { fixtureExtraReviewers = nil }()
	return resumableRunFixture(t)
}

// occupyRuntimeDir takes the attempt's runtime directory, as a resume does
// just before its claim.
func occupyRuntimeDir(t *testing.T, run ReviewRun) string {
	t.Helper()
	dir, _ := reviewRunRuntimeDirPath(runtimeSourceOf(run))
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(dir) })
	return dir
}

// The plans' waits for another continuation's claim end with the dispatch's
// context (origin review round 3, N11).
func TestThePlansWaitsEndWithTheirContext(t *testing.T) {
	f := resumableWithOther(t)
	occupyRuntimeDir(t, f.run)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for name, plan := range map[string]func() error{
		"resume": func() error { _, err := DispatchPlans(f.store).PlanReviewResumeContext(ctx, f.run.RunID); return err },
		"handoff": func() error {
			_, err := DispatchPlans(f.store).PlanReviewHandoffContext(ctx, f.run.RunID, "other")
			return err
		},
	} {
		start := time.Now()
		if err := plan(); !errors.Is(err, context.Canceled) || time.Since(start) > time.Second {
			t.Fatalf("a cancelled %s plan: %v after %s", name, err, time.Since(start))
		}
	}
}

// The handoff plan's pending branches, reached while it waits for another
// continuation: a claim taken meanwhile makes it pending; a resume ended
// meanwhile refuses it; this agent's handoff ended meanwhile is its answer
// (origin review round 2, N7).
func TestTheHandoffPlansPendingBranches(t *testing.T) {
	defer func() { beforeContinuationAwait = func() {} }()
	meanwhile := func(f runProvenanceFixture, dir string, kind string) func() {
		return func() {
			beforeContinuationAwait = func() {}
			if kind == "claim" {
				if err := claimReviewContinuation(f.store.Root, f.run, time.Now()); err != nil {
					t.Fatal(err)
				}
				return
			}
			os.Remove(dir)
			var plan DispatchPlan
			var err error
			if kind == "resume" {
				plan, err = DispatchPlans(f.store).PlanReviewResume(f.run.RunID)
			} else {
				plan, err = DispatchPlans(f.store).PlanReviewHandoff(f.run.RunID, "other")
			}
			if err != nil {
				t.Fatal(err)
			}
			if run, err := DispatchRuns(f.store).RunReviewDispatch(plan, time.Now); err != nil || run.Status != ReviewRunCompleted {
				t.Fatalf("the %s meanwhile: %+v %v", kind, run, err)
			}
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
		}
	}

	f := resumableWithOther(t)
	beforeContinuationAwait = meanwhile(f, occupyRuntimeDir(t, f.run), "claim")
	if plan, err := DispatchPlans(f.store).PlanReviewHandoff(f.run.RunID, "other"); err != nil || plan.PendingContinuation == nil {
		t.Fatalf("a claim taken meanwhile: %+v %v", plan.PendingContinuation, err)
	}

	g := resumableWithOther(t)
	beforeContinuationAwait = meanwhile(g, occupyRuntimeDir(t, g.run), "resume")
	if _, err := DispatchPlans(g.store).PlanReviewHandoff(g.run.RunID, "other"); err == nil || !strings.Contains(err.Error(), "already continued") {
		t.Fatalf("a resume ended meanwhile: %v", err)
	}

	h := resumableWithOther(t)
	beforeContinuationAwait = meanwhile(h, occupyRuntimeDir(t, h.run), "handoff")
	if plan, err := DispatchPlans(h.store).PlanReviewHandoff(h.run.RunID, "other"); err != nil || plan.Existing == nil || plan.Existing.HandsOffFrom != h.run.RunID {
		t.Fatalf("this agent's handoff ended meanwhile: %+v %v", plan.Existing, err)
	}
}

// A run whose recorded runtime name is a random one of an earlier engine is
// resumed end to end in that directory (origin review round 1, N2).
func TestARunWithARandomRuntimeNameIsResumed(t *testing.T) {
	const random = "pose-review-run-1504287996"
	reviewRuntimeSourceHook = func(string) string { return random }
	f := resumableRunFixture(t)
	reviewRuntimeSourceHook = func(source string) string { return source }
	if f.run.Safety == nil || f.run.Safety.RuntimeID != random {
		t.Fatalf("the predecessor's runtime name: %+v", f.run.Safety)
	}
	plan, err := DispatchPlans(f.store).PlanReviewResume(f.run.RunID)
	if err != nil {
		t.Fatal(err)
	}
	run, err := DispatchRuns(f.store).RunReviewDispatch(plan, time.Now)
	if err != nil || run.Status != ReviewRunCompleted || run.Safety == nil || run.Safety.RuntimeID != random {
		t.Fatalf("the resumed run: %+v %v", run.Safety, err)
	}
}

// The claim-publication conflict, reached through beforeContinuationClaim:
// another resume that took the directory and ended first is the answer; a
// handoff that ended first refuses this resume (origin review round 3, N10).
func TestAClaimPublicationConflictIsAnsweredByTheWinner(t *testing.T) {
	for _, winnerKind := range []string{"resume", "handoff"} {
		f := resumableWithOther(t)
		plan, err := DispatchPlans(f.store).PlanReviewResume(f.run.RunID)
		if err != nil {
			t.Fatal(err)
		}
		var winner ReviewRun
		beforeContinuationClaim = func() {
			beforeContinuationClaim = func() {}
			dir, _ := reviewRunRuntimeDirPath(runtimeSourceOf(f.run))
			if err := os.Remove(dir); err != nil {
				t.Fatal(err)
			}
			var other DispatchPlan
			if winnerKind == "resume" {
				other, err = DispatchPlans(f.store).PlanReviewResume(f.run.RunID)
			} else {
				other, err = DispatchPlans(f.store).PlanReviewHandoff(f.run.RunID, "other")
			}
			if err != nil {
				t.Fatal(err)
			}
			if winner, err = DispatchRuns(f.store).RunReviewDispatch(other, time.Now); err != nil {
				t.Fatal(err)
			}
		}
		got, err := DispatchRuns(f.store).RunReviewDispatch(plan, time.Now)
		beforeContinuationClaim = func() {}
		switch winnerKind {
		case "resume":
			if err != nil || winner.RunID == "" || got.RunID != winner.RunID {
				t.Fatalf("a lost claim to a resume: %s %v, winner %s", got.RunID, err, winner.RunID)
			}
		case "handoff":
			if err == nil || !strings.Contains(err.Error(), "handed off") {
				t.Fatalf("a lost claim to a handoff: %+v %v", got, err)
			}
		}
	}
}
