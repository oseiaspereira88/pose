package cli

import (
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 26, close-orders N701: a --commit close of a scope already
// done runs its hooks inside the write guard, so it waits for a governed
// writer instead of publishing beside it.
func TestACommitRecoveryOfADoneScopeTakesTheWriteGuard(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if doc.Batch.scope("beta").State != batchClosed {
		t.Fatalf("the fixture did not close beta: %s", out)
	}
	wt := doc.Batch.Worktree
	store := cliGovernedStore(wt)
	if plan, err := posemodel.CloseoutPlans(store).PlanCloseout("spec:beta"); err != nil || !plan.LifecycleDone {
		t.Fatalf("beta is not done: %+v %v", plan, err)
	}
	ran := false
	hook := &closeCommitHook{before: func(string) error { ran = true; return nil }, after: func(string, *posemodel.OperationResult) {}}
	_ = posemodel.WithGovernanceWriteGuard("test.hold", []posemodel.ProjectRead{store}, func([]posemodel.ProjectRead) error {
		applyClosePlanWith(wt, store, "spec:beta", "apply", "", "", false, hook)
		return nil
	})
	if ran {
		t.Fatal("N701: a commit recovery ran its hooks beside a governed writer")
	}
}

// Batch round 27, N809: without --commit or --commit-records a close of a
// scope already done verifies read-only, beside a governed writer.
func TestATerminalCloseWithoutPublicationStaysReadOnly(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if doc.Batch.scope("beta").State != batchClosed {
		t.Fatalf("the fixture did not close beta: %s", out)
	}
	wt := doc.Batch.Worktree
	store := cliGovernedStore(wt)
	code, got := 0, ""
	_ = posemodel.WithGovernanceWriteGuard("test.hold", []posemodel.ProjectRead{store}, func([]posemodel.ProjectRead) error {
		code, got = runPose(t, wt, "close", "spec:beta", "--apply")
		return nil
	})
	if code != 0 {
		t.Fatalf("N809: a terminal verification without publication waited on the writer: %d %s", code, got)
	}
}
