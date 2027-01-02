package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 30, N20 and N21: a triage file line that is not UTF-8 is
// refused with its line number, and a file that cannot be read still
// answers --json with a JSON document.
func TestATriageFileIsReadAsWrittenAndAnswersJSON(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "tri.tsv")
	if err := os.WriteFile(path, []byte("alpha\tF1\twait\tfine\nalpha\tF2\twait\tbad \xff byte\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readTriageFile(path); err == nil || !strings.Contains(err.Error(), ":2:") {
		t.Fatalf("N20: an invalid line was taken: %v", err)
	}
	root := t.TempDir()
	code, out := runPose(t, root, "review", "batch", "triage", "--from", filepath.Join(root, "missing.tsv"), "--json")
	start := strings.Index(out, "{")
	var doc map[string]any
	if code == 0 || start < 0 || json.Unmarshal([]byte(out[start:]), &doc) != nil {
		t.Fatalf("N21: a missing file did not answer JSON: %d %s", code, out)
	}
}
