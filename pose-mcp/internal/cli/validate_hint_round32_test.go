package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 32, N402: the off-path results advice is said before the run,
// so a run whose plan export fails after the off-path JSON was written still
// names the canonical command.
func TestTheEvidenceAdviceSurvivesALaterFailure(t *testing.T) {
	t.Parallel()
	root, _ := installedInstance(t)
	if err := os.WriteFile(filepath.Join(root, "blocker"), []byte("a file\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := runPose(t, root, "validate", "--tolerant", "--json-out", "elsewhere.json", "--emit-plan", "blocker/plan.json")
	if code == 0 {
		t.Fatalf("the plan export into a file did not fail: %s", out)
	}
	if !strings.Contains(out, "not the closeout evidence") || !strings.Contains(out, "pose validate --json-out") {
		t.Fatalf("N402: a failed run names no canonical command (%d): %s", code, out)
	}
}
