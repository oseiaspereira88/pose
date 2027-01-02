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
	t.Parallel()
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
	all, _ := posemodel.ReviewRuns(posemodel.Store{Root: root}).ListReviewRuns("")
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
	t.Parallel()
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

// Batch round 15, convergence N1: with the rule in the policy, a request
// binds the brief the dispatch renders, and the preview shows the rule.
func TestARequestBindsTheBriefWithTheConvergenceRule(t *testing.T) {
	t.Parallel()
	root, _, _ := cliProvenanceInstance(t, func(root, _ string) {
		path := filepath.Join(root, ".pose/policy/review.json")
		policy := map[string]any{}
		raw, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(raw, &policy) != nil {
			t.Fatal(err)
		}
		policy["convergence"] = map[string]any{"blocks": "high-or-contract", "confirmation_after_round": 10}
		raw, _ = json.Marshal(policy)
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	})
	if code, out := runPose(t, root, "review", "brief", "spec:alpha"); code != 0 || !strings.Contains(out, "Convergence rule (from the project's review policy") {
		t.Fatalf("the brief preview omits the rule: %d %s", code, out)
	}
	code, out := runPose(t, root, "review", "request", "spec:alpha", "--kind", "delegated-review", "--apply", "--json")
	var opened posemodel.ActionRequestView
	if code != 0 || json.Unmarshal([]byte(out), &opened) != nil {
		t.Fatalf("request: %d %s", code, out)
	}
	if _, out := runPose(t, root, "delegate", "review", "spec:alpha", "--request", opened.Request.ID, "--agent", "fake"); strings.Contains(out, "brief changed") || !strings.Contains(out, "delegate.safety=") {
		t.Fatalf("a request opened just now was refused: %s", out)
	}
}

// Batch round 15, N2: a bare draft outside the parser's bounds or with an
// identifier the parser refuses gives no advice.
func TestABareDraftOutsideTheBoundsGivesNoAdvice(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	path := filepath.Join(root, ".pose/policy/review.json")
	raw, _ := os.ReadFile(path)
	var policy map[string]any
	_ = json.Unmarshal(raw, &policy)
	policy["convergence"] = map[string]any{"blocks": "high-or-contract", "confirmation_after_round": 10}
	raw, _ = json.Marshal(policy)
	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", string(raw))
	store := posemodel.Store{Root: root}
	good := `{"schema":"` + posemodel.ReviewDraftSchema + `","decision":"changes-requested","findings":[{"id":"F1","severity":"low","disposition":"blocker","summary":"x","action":"y"}]}`
	if len(convergenceAdvice(posemodel.ReviewSettingsFor(store.Root, store.FS), nil, good)) == 0 {
		t.Fatal("control: a low blocker gave no advice")
	}
	bad := strings.Replace(good, `"id":"F1"`, `"id":"F1\nforged line"`, 1)
	if advice := convergenceAdvice(posemodel.ReviewSettingsFor(store.Root, store.FS), nil, bad); len(advice) != 0 {
		t.Fatalf("a draft the parser refuses gave advice: %q", advice)
	}
}
