package cli

import (
	"os"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 26, close-orders N702: a retry that commits nothing keeps the
// marker of a transition whose commit is still owed; a published commit
// removes it.
func TestAnOwedCloseCommitKeepsItsMarkerAcrossRetries(t *testing.T) {
	t.Parallel()
	root := newGitRepo(t)
	m := &closeCommitMarker{Ref: "spec:alpha", Transitioned: true}
	path, err := closeCommitMarkerPath(root, m.Ref)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveCloseCommitMarker(root, *m); err != nil {
		t.Fatal(err)
	}
	settleCloseCommitMarker(root, m, nil, "nothing committed: the spec did not transition, and the close left no change", &posemodel.OperationResult{})
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("N702: a retry that committed nothing dropped the owed commit's marker: %v", err)
	}
	settleCloseCommitMarker(root, m, nil, "3 path(s) in abc under POSE-Spec: alpha", &posemodel.OperationResult{})
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a published commit kept the marker: %v", err)
	}
}
