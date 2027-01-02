package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 33, N4 of pose-operator-scripts-become-verbs: a triage
// record with uncommitted changes is refused before it is written, so the
// rollback of a rejected commit cannot discard that work.
func TestATriageRefusesADirtyRecord(t *testing.T) {
	t.Parallel()
	f1 := `{"id":"F1","severity":"low","disposition":"follow-up","summary":"name the package after its role","action":"rename it","owner":"@pose-maintainers","review_by":"2027-01-31"}`
	root := batchInstance(t, "", f1)
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if code != 0 || doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("beta was not held for triage: %d %s", code, out)
	}
	wt := doc.Batch.Worktree
	rel := triageRecordRel(wt, "beta", doc.Batch.scope("beta").Run)
	path := filepath.Join(wt, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	work := []byte("{\"hand\":\"edited\"}\n")
	if err := os.WriteFile(path, work, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, out := runBatch(t, root, "triage", "beta", "F1", "wait", "--reason", "a rename is its own change"); code == 0 || !strings.Contains(out, "uncommitted changes") {
		t.Fatalf("N4: a dirty record was overwritten: %d %s", code, out)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(work) {
		t.Fatalf("N4: the uncommitted record was lost: %q %v", got, err)
	}
}
