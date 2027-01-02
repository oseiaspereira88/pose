package cli

import (
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// A plan blocked at its context does not read the checkpoint's completed
// steps as lost: the context blocker is what the caller acts on (batch
// round 15, the demo's uncommitted reviewer attestation).
func TestABlockedContextLosesNoCheckpointedStep(t *testing.T) {
	t.Parallel()
	cp := posemodel.CloseoutCheckpoint{Completed: []string{posemodel.CloseoutStepEvidence, posemodel.CloseoutStepIndex, posemodel.CloseoutStepSeal}}
	blocked := posemodel.CloseoutPlan{Steps: []posemodel.CloseoutPlanStep{
		{ID: posemodel.CloseoutStepContext, State: posemodel.CloseoutStateBlocked},
		{ID: posemodel.CloseoutStepEvidence, State: posemodel.CloseoutStatePending},
	}}
	if lost := checkpointNotReflected(cp, blocked); len(lost) != 0 {
		t.Fatalf("a blocked context read as lost steps: %v", lost)
	}
	open := posemodel.CloseoutPlan{Steps: []posemodel.CloseoutPlanStep{
		{ID: posemodel.CloseoutStepContext, State: posemodel.CloseoutStateDone},
		{ID: posemodel.CloseoutStepEvidence, State: posemodel.CloseoutStatePending},
	}}
	if lost := checkpointNotReflected(cp, open); len(lost) == 0 {
		t.Fatal("an evaluated plan no longer reports a lost step")
	}
}
