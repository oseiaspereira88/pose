package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Spec pose-operator-scripts-become-verbs R3: a triage file records every
// decision in one pass, one commit per scope, and closes the approval it
// settles; a file with one invalid line records nothing.
func TestATriageFileRecordsEveryDecisionOrNone(t *testing.T) {
	t.Parallel()
	f1 := `{"id":"F1","severity":"low","disposition":"follow-up","file":"pose-mcp/beta.go","line":1,"summary":"name the package after its role","action":"rename it","owner":"@pose-maintainers","review_by":"2027-01-31"}`
	f2 := `{"id":"F2","severity":"low","disposition":"follow-up","summary":"bound the read","action":"bound it","owner":"@pose-maintainers","review_by":"2027-01-31"}`
	root := batchInstance(t, "", f1, f2)
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if code != 0 || doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("beta was not held for triage: %d %s", code, out)
	}
	wt := doc.Batch.Worktree
	before := batchLog(t, wt, 1)[0]
	file := filepath.Join(t.TempDir(), "triage.tsv")
	write := func(body string) {
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("# decisions\nbeta\tF1\twait\ta rename is its own change\nbeta\tF9\twait\tno such follow-up\n")
	if code, _, out := runBatch(t, root, "triage", "--from", file); code == 0 || !strings.Contains(out, "no follow-up F9") {
		t.Fatalf("R3: a file with an invalid line was accepted: %s", out)
	}
	if now := batchLog(t, wt, 1)[0]; now != before {
		t.Fatalf("R3: an invalid file recorded a decision: %q", now)
	}
	write("beta\tF1\twait\ta rename is its own change\nspec:beta\tF2\twait\tbounded enough for now\n")
	code, doc, out = runBatch(t, root, "triage", "--from", file)
	if code != 0 || doc.Batch.scope("beta").State != batchClosed {
		t.Fatalf("R3: the file did not record both decisions and close beta: %d %s", code, out)
	}
	if n := strings.Count(groupGit(t, wt, "log", "--format=%s"), "record the triage of spec:beta follow-up F1, F2"); n != 1 {
		t.Fatalf("R3: the scope's decisions were not committed once: %d", n)
	}
}
