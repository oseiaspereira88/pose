package cli

import (
	"errors"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 20, close-orders N303: the close commits only its outputs: an
// instance path outside them (knowledge here) is left, even when it changed
// while the close ran.
func TestACloseCommitsOnlyItsOutputDirectories(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	held := false
	hook := &closeCommitHook{
		before: func(string) error { return nil },
		after: func(r string, _ *posemodel.OperationResult) {
			err := posemodel.WithGovernanceWriteGuard("test.second-writer", []posemodel.ProjectRead{cliGovernedStore(root)}, func([]posemodel.ProjectRead) error { return nil })
			held = errors.Is(err, posemodel.ErrGovernanceWriteGuardBusy)
		},
	}
	applyClosePlanWith(root, cliGovernedStore(root), "spec:bundle", "apply", "", "agent:closeout-reviewer", false, hook)
	if !held {
		t.Fatal("N303: the close's commit ran outside its write guard")
	}
}
