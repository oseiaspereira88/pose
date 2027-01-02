package cli

import "github.com/harne8/pose-mcp/internal/core"

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-done-spec-keeps-its-sealed-plan R4, R5.

func unstablePlan(done bool, freshness string) posemodel.CloseoutPlan {
	plan := posemodel.CloseoutPlan{Scope: "spec:x", LifecycleDone: done}
	if freshness != "" {
		plan.ReadView = &posemodel.ReadViewMetadata{Freshness: freshness}
	}
	return plan
}

func TestAStopOnAnUnknownViewOfADoneScopeLeavesNoCheckpoint(t *testing.T) {
	t.Parallel()
	verify := posemodel.CloseoutPlanStep{ID: posemodel.CloseoutStepVerify, State: posemodel.CloseoutStateBlocked}
	if !closeoutStopLeavesNoCheckpoint(unstablePlan(true, posemodel.ReadViewFreshnessUnknown), verify) {
		t.Fatal("the verification of a done scope stopped on an unknown read view must leave no checkpoint")
	}
}

func TestEveryOtherStopStillRecordsItsCheckpoint(t *testing.T) {
	t.Parallel()
	blocked := func(id string) posemodel.CloseoutPlanStep {
		return posemodel.CloseoutPlanStep{ID: id, State: posemodel.CloseoutStateBlocked}
	}
	cases := map[string]struct {
		plan posemodel.CloseoutPlan
		step posemodel.CloseoutPlanStep
	}{
		"a lifecycle not done":       {unstablePlan(false, posemodel.ReadViewFreshnessUnknown), blocked(posemodel.CloseoutStepVerify)},
		"a current read view":        {unstablePlan(true, posemodel.ReadViewFreshnessCurrent), blocked(posemodel.CloseoutStepVerify)},
		"no read view":               {unstablePlan(true, ""), blocked(posemodel.CloseoutStepVerify)},
		"another step":               {unstablePlan(true, posemodel.ReadViewFreshnessUnknown), blocked(posemodel.CloseoutStepMechanical)},
		"a step that is not blocked": {unstablePlan(true, posemodel.ReadViewFreshnessUnknown), posemodel.CloseoutPlanStep{ID: posemodel.CloseoutStepVerify, State: posemodel.CloseoutStatePending}},
	}
	for name, c := range cases {
		if closeoutStopLeavesNoCheckpoint(c.plan, c.step) {
			t.Errorf("%s: a stop that is progress or a real blocker lost its checkpoint", name)
		}
	}
}

// R4, on the path both modes share: a call that ends at the stop clears a checkpoint an
// earlier stop left and says where the state is.
func TestTheStopOnUnstableInputsClearsAnOlderCheckpointAndSaysWhereTheStateIs(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	store := posemodel.Store{Root: root}
	checkpoint := filepath.Join(root, ".pose/closeout-plans/spec-bundle.json")
	for _, resume := range []string{"`pose close spec:bundle --resume`"} {
		mustWrite(t, checkpoint, `{"schema_version":1,"scope":"spec:bundle","started_at":"2026-11-08T00:00:00Z","plan_digest":"sha256:old","completed":["context"],"last_error":"verify: unknown"}`)
		result := core.NewOperationResult("close.apply", "spec:bundle")
		out := stopOnUnstableInputs(posemodel.Checkpoints(store), "spec:bundle", resume, &result, posemodel.CloseoutStepVerify, "governance read view is unknown")
		if out.Outcome != posemodel.OutcomeBlocked || out.Error == nil || out.Error.Cause != "terminal-verification-unstable-inputs" || !out.Resumable {
			t.Fatalf("the stop was not reported as one on unstable inputs: %+v", out)
		}
		if !strings.Contains(out.NextAction, "no checkpoint is kept for this stop") || !strings.Contains(out.NextAction, resume) {
			t.Fatalf("the result does not say where the state is: %q", out.NextAction)
		}
		if _, err := os.Stat(checkpoint); err == nil {
			t.Fatal("a checkpoint of the stop was kept")
		}
	}
}

func TestAStopWhoseCheckpointCannotBeRemovedSaysSo(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	store := posemodel.Store{Root: root}
	// A directory where the checkpoint file would be: it cannot be removed as a file.
	dir := filepath.Join(root, ".pose/closeout-plans/spec-bundle.json")
	mustWrite(t, filepath.Join(dir, "keep"), "x")
	result := core.NewOperationResult("close.apply", "spec:bundle")
	out := stopOnUnstableInputs(posemodel.Checkpoints(store), "spec:bundle", "`pose close spec:bundle --resume`", &result, posemodel.CloseoutStepVerify, "governance read view is unknown")
	if strings.Contains(out.NextAction, "no checkpoint is kept") || !strings.Contains(out.NextAction, "could not be removed") || len(out.Unconfirmed) == 0 {
		t.Fatalf("the result claims a state it is not in: %q %+v", out.NextAction, out.Unconfirmed)
	}
}

func TestStorageResidueUnstableStopPreservesSharedRecord(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	store := posemodel.Store{Root: root}
	checkpoint := filepath.Join(root, ".pose/closeout-plans/spec-bundle.json")
	mustWrite(t, checkpoint, `{"schema_version":1,"scope":"spec:bundle","started_at":"2026-11-08T00:00:00Z","plan_digest":"sha256:old","completed":["context"]}`)
	if err := os.Link(checkpoint, checkpoint+".shared"); err != nil {
		t.Fatal(err)
	}
	result := core.NewOperationResult("close.apply", "spec:bundle")
	out := stopOnUnstableInputs(posemodel.Checkpoints(store), "spec:bundle", "resume", &result, posemodel.CloseoutStepVerify, "unstable")
	if _, err := os.Stat(checkpoint); err != nil || len(out.Unconfirmed) != 1 || strings.Contains(out.NextAction, "by hand") {
		t.Fatal(out, err)
	}
}
