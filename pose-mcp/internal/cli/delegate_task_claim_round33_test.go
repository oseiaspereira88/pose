package cli

import (
	"path/filepath"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 33, N10: a continuation that stops before any run of it is
// recorded gives its claim back, so a retry can continue the run.
func TestAContinuationThatNeverStartsGivesItsClaimBack(t *testing.T) {
	root, _, prompt := taskInstance(t)
	if code, out, errOut := runPoseSplit(t, root, "delegate", "task", prompt, "--agent", "limited", "--label", "claim"); code == 0 {
		t.Fatalf("fixture: the limited task completed: %s %s", out, errOut)
	}
	runs, _ := (posemodel.DelegationTasks{Root: root}).ReadDelegationTaskRuns()
	if len(runs) != 1 {
		t.Fatalf("runs: %v", runs)
	}
	missingTemp := filepath.Join(t.TempDir(), "missing")
	// Windows reads TMP or TEMP, not TMPDIR (batch round 37, reclaims
	// S13).
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, missingTemp)
	}
	code, out, errOut := runPoseSplit(t, root, "delegate", "resume", runs[0].RunID, "--prompt", prompt)
	if code == 0 {
		t.Fatalf("fixture: the continuation started without a temporary directory: %s %s", out, errOut)
	}
	if after, _ := (posemodel.DelegationTasks{Root: root}).ReadDelegationTaskRuns(); len(after) != 1 {
		t.Fatalf("fixture: a run of the continuation was recorded: %v", after)
	}
	if claims, _ := filepath.Glob(filepath.Join(filepath.Dir(runs[0].Path), "*.continued")); len(claims) != 0 {
		t.Fatalf("N10: the claim of a continuation that never started stayed: %v (%s %s)", claims, out, errOut)
	}
}
