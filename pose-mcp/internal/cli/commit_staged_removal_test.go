package cli

import (
	"os/exec"
	"strings"
	"testing"
)

// TestPoseCommitTakesARemovalGitRmStaged covers spec
// pose-operator-flow-gaps-of-2026-12-15 R1: a path git rm already removed
// from the working tree and the index is committed as a removal, and the
// spec claims it as removed.
func TestPoseCommitTakesARemovalGitRmStaged(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	git("rm", "-q", "lib/old.go")
	var code int
	var out string
	inDir(t, root, func() {
		code, out = runPose(t, root, "commit", "--spec", "alpha", "-m", "chore: drop old", "lib/old.go")
	})
	if code != 0 || !strings.Contains(out, "commit=") {
		t.Fatalf("R1: a staged removal was refused: %d %s", code, out)
	}
	files, _ := exec.Command("git", "-C", root, "show", "--name-status", "--format=", "HEAD").Output()
	if !strings.Contains(string(files), "D\tlib/old.go") {
		t.Fatalf("R1: the commit holds %q", files)
	}
	spec, _ := exec.Command("git", "-C", root, "show", "HEAD:.pose/specs/alpha.md").Output()
	if !strings.Contains(string(spec), "- removed: lib/old.go") {
		t.Fatalf("R1: the removal was not claimed: %s", spec)
	}
}
