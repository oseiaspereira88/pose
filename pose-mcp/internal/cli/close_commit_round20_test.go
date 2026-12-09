package cli

import (
	"errors"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 20, close-orders N303: the close commits only its outputs: an
// instance path outside them (knowledge here) is left, even when it changed
// while the close ran.
func TestACloseCommitsOnlyItsOutputDirectories(t *testing.T) {
	root := t.TempDir()
	changed := []string{".pose/knowledge/notes/x.md", ".pose/specs/2026-12-08-x.md", ".pose/state/x.json"}
	paths, left := closeoutCommitSelection(root, changed, nil)
	if len(paths) != 2 || len(left) != 1 || left[0] != ".pose/knowledge/notes/x.md" {
		t.Fatalf("N303: committed %v, left %v", paths, left)
	}
}

// Batch round 20, close-orders N303: the commit's selection runs inside the
// close's write guard: another governed writer cannot take the root while
// the close selects and commits what it changed.
func TestACloseCommitsUnderItsWriteGuard(t *testing.T) {
	root := reviewBundleCLIFixture(t)
	held := false
	hook := &closeCommitHook{
		before: func(string) {},
		after: func(r string, _ *posemodel.OperationResult) {
			err := posemodel.WithGovernanceWriteGuard("test.second-writer", []posemodel.Store{cliGovernedStore(root)}, func([]posemodel.Store) error { return nil })
			held = errors.Is(err, posemodel.ErrGovernanceWriteGuardBusy)
		},
	}
	applyClosePlanWith(root, cliGovernedStore(root), "spec:bundle", "apply", "", "agent:closeout-reviewer", false, hook)
	if !held {
		t.Fatal("N303: the close's commit ran outside its write guard")
	}
}

// Batch round 20: a close regenerates the index after its transition, so a
// second close in the same tree does not stop on a stale generation; one it
// could not regenerate is named, with the command (this fixture's delivery
// profile is not one the index knows, so the regeneration is refused).
func TestAClosedSpecRegeneratesTheIndex(t *testing.T) {
	root := reviewBundleCLIFixture(t)
	code, out := runPose(t, root, "close", "spec:bundle", "--apply", "--reviewer", "agent:closeout-reviewer")
	if code != 0 || !strings.Contains(out, "result=closed") {
		t.Fatalf("close: %d %s", code, out)
	}
	if !strings.Contains(out, "closeout_plan.unconfirmed.index=the spec is closed and the index was not regenerated") || !strings.Contains(out, "run `pose index`") {
		t.Fatalf("the close did not regenerate the index after its transition: %s", out)
	}
}
