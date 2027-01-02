package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 32, N401: a results path that starts with a dash is passed to
// validate as an operand, not read as an option, so the batch and the close
// regenerate it.
func TestADashedResultsPathIsAnOperand(t *testing.T) {
	t.Parallel()
	root, _ := installedInstance(t)
	if code, out := runPose(t, root, "validate", "--tolerant", "--json-out", "--results.json"); code != 2 {
		t.Fatalf("the raw dashed path was not refused as an option (%d): %s", code, out)
	}
	if got := pathOperand("--results.json"); got != "./--results.json" {
		t.Fatalf("N401: operand %q", got)
	}
	if got := pathOperand(".pose/results/x.json"); got != ".pose/results/x.json" {
		t.Fatalf("an ordinary path changed: %q", got)
	}
	if code, out := runPose(t, root, "validate", "--tolerant", "--json-out", pathOperand("--results.json")); code == 2 {
		t.Fatalf("N401: the dashed operand was refused: %s", out)
	}
	if _, err := os.Stat(filepath.Join(root, "--results.json")); err != nil {
		t.Fatalf("N401: the results were not written: %v", err)
	}
}
