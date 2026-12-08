package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-review-convergence-is-policy: the policy's rule reaches the
// reviewer in the run's recorded brief notes (R2), and draft-check advises on
// a blocker the rule makes a follow-up (R3).
func TestTheConvergenceRuleReachesTheReviewer(t *testing.T) {
	root := batchInstance(t, "")
	path := filepath.Join(root, ".pose/policy/review.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var policy map[string]any
	_ = json.Unmarshal(raw, &policy)
	policy["convergence"] = map[string]any{"blocks": "high-or-contract", "confirmation_after_round": 10}
	raw, _ = json.Marshal(policy)
	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", string(raw))
	groupGit(t, root, "commit", "-q", "-am", "convergence", "-m", "POSE-Spec: batchspec")
	// Through the batch, which validates, indexes and seals at its head.
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if code != 0 {
		t.Fatalf("run: %s", out)
	}
	root = doc.Batch.Worktree
	all, _ := posemodel.Store{Root: root}.ListReviewRuns("")
	var run *posemodel.ReviewRun
	for i := range all {
		if all[i].Scope == "spec:beta" {
			run = &all[i]
		}
	}
	if run == nil || !strings.Contains(run.BriefNotes, "Convergence rule (from the project's review policy") {
		t.Fatalf("R2: the run's brief notes do not carry the rule: %+v", run)
	}
	bundle := run.BundleID
	draft := filepath.Join(t.TempDir(), "draft.json")
	if err := os.WriteFile(draft, []byte(`{"schema":"pose.review.draft/v1","decision":"changes-requested","findings":[{"id":"L1","severity":"low","disposition":"blocker","summary":"naming"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, out, errOut := runPoseSplit(t, root, "review", "draft-check", "--draft", draft, bundle)
	if !strings.Contains(out+errOut, "Convergence rule (advisory") || !strings.Contains(out+errOut, "L1 is a low blocker") {
		t.Fatalf("R3: draft-check gave no convergence advice: %s %s", out, errOut)
	}
}

// Batch round 14, convergence F6: notes at the --note-file limit still
// dispatch when the policy puts its rule before them.
func TestNotesAtTheLimitDispatchWithTheRule(t *testing.T) {
	root := batchInstance(t, "")
	path := filepath.Join(root, ".pose/policy/review.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var policy map[string]any
	_ = json.Unmarshal(raw, &policy)
	policy["convergence"] = map[string]any{"blocks": "high-or-contract", "confirmation_after_round": 10}
	raw, _ = json.Marshal(policy)
	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", string(raw))
	groupGit(t, root, "commit", "-q", "-am", "convergence", "-m", "POSE-Spec: batchspec")
	note := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(note, []byte(strings.Repeat("n", posemodel.ReviewNotesMaxBytes)), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver", "--note-file", note)
	if beta := doc.Batch.scope("beta"); code != 0 || beta.State != batchClosed {
		t.Fatalf("notes at the limit did not dispatch with the rule: %d %s", code, out)
	}
}
