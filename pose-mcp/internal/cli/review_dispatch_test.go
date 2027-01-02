package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// dispatchInstance is a git repository with a sealed bundle whose sealed
// commit exists, as dispatch needs.
func dispatchInstance(t *testing.T) string { return dispatchInstanceWith(t, nil) }

// dispatchInstanceWith is dispatchInstance with a hook that runs after the files are written and
// before the commit that is sealed.
func dispatchInstanceWith(t *testing.T, beforeCommit func(root string, git func(args ...string) string), additionalPaths ...posemodel.ObservedPath) string {
	t.Helper()
	root := newDetachedFixtureRoot(t)
	writeCloseoutCLIFile(t, root, ".gitignore", "scratch/\n")
	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", `{"schema_version":2,"enabled":true,"adopted_at":"2026-08-02","profiles":{"spec":"spec-closeout@1"},"review_bundles":true,"review_bundles_adopted_at":"2026-08-14"}`)
	writeCloseoutCLIFile(t, root, ".pose/review-profiles/spec-closeout.json", `{"schema_version":1,"id":"spec-closeout","version":1,"scope":"spec","criteria":[{"id":"correctness","description":"reviewed"}]}`)
	writeCloseoutCLIFile(t, root, ".pose/specs/alpha/spec.md", "---\nslug: alpha\nstatus: in-progress\ncreated_at: 2026-08-02\ncompleted_at:\n---\n\n# Spec: alpha\n\n## 2. Requirements\n- R1: works\n\n## 6. Validation\n\n### Requirement trace\n- R1 [satisfied] test:TestFixture\n")
	writeCloseoutCLIFile(t, root, "pose-mcp/lib.go", "package posemcp\n")
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("add", "-A")
	if beforeCommit != nil {
		beforeCommit(root, git)
	}
	git("commit", "-q", "-m", "alpha")
	head := git("rev-parse", "HEAD")
	graph := posemodel.DeliveryIntegrityGraph{
		SchemaVersion:    1,
		ProvenanceDigest: "sha256:1111111111111111111111111111111111111111111111111111111111111111",
		ChangeSets: []posemodel.ChangeSet{{
			ID: "cs-alpha", Spec: "alpha", Selector: "range:" + head + ".." + head, Base: head, Head: head, ResolvedBase: head, ResolvedHead: head,
			Paths:      append([]posemodel.ObservedPath{{Action: "modified", Path: "pose-mcp/lib.go"}}, additionalPaths...),
			DiffDigest: "sha256:2222222222222222222222222222222222222222222222222222222222222222",
		}},
		Deliveries:        []posemodel.DeliveryTarget{{Spec: "alpha", Ref: "contract:alpha-api", Kind: "contract", ID: "alpha-api", Module: "pose-mcp", Profile: "api-contract", Entrypoint: "pose-mcp/lib.go"}},
		ValidationResults: []posemodel.DeliveryValidationResult{{ID: "val-alpha", Module: "pose-mcp", Check: "go-test", EvidenceClass: "integration", Severity: "required", Outcome: "pass", GitHead: head, ProvenanceDigest: "sha256:1111111111111111111111111111111111111111111111111111111111111111"}},
		Reverse:           map[string][]string{"pose-mcp/lib.go": {"alpha"}},
	}
	rawGraph, _ := json.Marshal(graph)
	writeCloseoutCLIFile(t, root, posemodel.InstanceRel(root, "indexes/delivery-integrity.json"), string(rawGraph))
	if code, out := runPose(t, root, "review", "bundle", "spec:alpha", "--seal"); code != 0 {
		t.Fatalf("seal: %s", out)
	}
	return root
}

func writeReviewers(t *testing.T, root string, adapters map[string]posemodel.ReviewerAdapter) {
	t.Helper()
	raw, _ := json.Marshal(posemodel.ReviewersPolicy{SchemaVersion: 1, Adapters: adapters})
	writeCloseoutCLIFile(t, root, posemodel.InstanceRel(root, "policy/reviewers.json"), string(raw))
}

// Spec pose-delegated-review-dispatch: a run reads the brief on stdin in a
// disposable worktree at the sealed commit, is recorded, and is failed when it
// edits files, times out, exits non-zero or exceeds its budget; dispatch never
// records an attestation and never touches the working tree.
func TestReviewDispatchRunsAndRecordsAdapters(t *testing.T) {
	t.Parallel()
	root := dispatchInstance(t)

	// R6: no adapter → the brief and the configuration needed.
	if code, out := runPose(t, root, "delegate", "review", "spec:alpha", "--agent", "codex", "--reason", "regression control"); code == 0 || !strings.Contains(out, "delegation.json") || !strings.Contains(out, "# Independent review of spec:alpha") {
		t.Fatalf("no adapter: %d %s", code, out)
	}

	writeReviewers(t, root, map[string]posemodel.ReviewerAdapter{
		"ok":     {Command: []string{"sh", "-c", "grep -q 'Independent review of spec:alpha' && git rev-parse HEAD > {output} && echo decision: approved >> {output}"}, Vendor: "test", Model: "ok-1", Timeout: "30s", MaxRunsPerBundle: 2},
		"fail":   {Command: []string{"sh", "-c", "cat >/dev/null; exit 3"}, Vendor: "test", Model: "fail-1", Timeout: "30s"},
		"slow":   {Command: []string{"sh", "-c", "cat >/dev/null; sleep 5"}, Vendor: "test", Model: "slow-1", Timeout: "300ms"},
		"editor": {Command: []string{"sh", "-c", "cat >/dev/null; echo changed >> pose-mcp/lib.go"}, Vendor: "test", Model: "edit-1", Timeout: "30s"},
		// Directory names do not authenticate an evidence producer.
		"tools": {Command: []string{"sh", "-c", "cat >/dev/null; mkdir -p .pose/assessments .pose/state && echo x > .pose/assessments/technical-debt.md && echo {} > .pose/state/technical-debt.json && echo decision: approved"}, Vendor: "test", Model: "tools-1", Timeout: "30s"},
	})
	if code, out := runPose(t, root, "delegate", "review", "spec:alpha", "--agent", "ok", "--dry-run"); code != 0 || !strings.Contains(out, "delegate.dry_run=true") {
		t.Fatalf("preview: %s", out)
	}
	before, _ := hashTree(root, true)

	code, out := runPose(t, root, "delegate", "review", "spec:alpha", "--agent", "ok", "--reason", "regression control")
	if code != 0 || !strings.Contains(out, "delegate.status=completed") || !strings.Contains(out, "attestation=not recorded") {
		t.Fatalf("ok run: %d %s", code, out)
	}
	runs, _ := posemodel.ReviewRuns(posemodel.Store{Root: root}).ListReviewRuns("")
	if len(runs) != 1 || runs[0].Vendor != "test" || runs[0].Model != "ok-1" || !strings.HasPrefix(runs[0].BriefDigest, "sha256:") || !strings.HasPrefix(runs[0].TranscriptDigest, "sha256:") {
		t.Fatalf("run record: %+v", runs)
	}
	if !strings.Contains(runs[0].Output, runs[0].SealedCommit) || !strings.Contains(runs[0].Output, "decision: approved") {
		t.Fatalf("the reviewer did not run at the sealed commit with the brief: %q", runs[0].Output)
	}

	if code, out := runPose(t, root, "delegate", "review", "spec:alpha", "--agent", "tools", "--reason", "regression control"); code == 0 || !strings.Contains(out, "delegate.status=failed") {
		t.Fatalf("an unauthenticated derived writer was accepted: %d %s", code, out)
	}
	for adapter, want := range map[string]string{"fail": "the reviewer command failed", "slow": "timeout", "editor": "changed files in the sealed worktree"} {
		code, out := runPose(t, root, "delegate", "review", "spec:alpha", "--agent", adapter, "--reason", "regression control")
		status := "failed"
		if adapter == "slow" {
			status = "interrupted"
		}
		if code == 0 || !strings.Contains(out, "delegate.status="+status) || !strings.Contains(out, want) {
			t.Fatalf("%s: %d %s", adapter, code, out)
		}
	}
	// Budget: ok allows two runs on this bundle.
	runPose(t, root, "delegate", "review", "spec:alpha", "--agent", "ok", "--reason", "regression control")
	if code, out := runPose(t, root, "delegate", "review", "spec:alpha", "--agent", "ok", "--reason", "regression control"); code == 0 || !strings.Contains(out, "budget exhausted") {
		t.Fatalf("budget: %d %s", code, out)
	}

	after, _ := hashTree(root, true)
	for path := range after {
		// .pose/review-private holds the git-ignored runtime marker of a run in progress.
		if strings.HasPrefix(path, ".pose/review-runs/") || strings.HasPrefix(path, ".pose/review-attempts/") || strings.HasPrefix(path, ".pose/review-run-ledger/") || strings.HasPrefix(path, ".pose/review-private/") {
			delete(after, path)
		}
	}
	if changes := diffTrees(before, after); len(changes) != 0 {
		t.Fatalf("dispatch touched the working tree: %+v", changes)
	}
	if atts, _ := posemodel.ReviewArchiveFor(posemodel.Store{Root: root}).ListReviewAttestations(""); len(atts) != 0 {
		t.Fatal("dispatch recorded an attestation")
	}
	if out, _ := exec.Command("git", "-C", root, "worktree", "list").Output(); strings.Count(string(out), "\n") != 1 {
		t.Fatalf("a review worktree was left behind: %s", out)
	}
	if entries, _ := os.ReadDir(filepath.Join(root, ".pose", "review-runs")); len(entries) != 12 {
		t.Fatalf("expected 6 actual runs with transcripts (quota refusal did not launch), found %d files", len(entries))
	}
}

// R7: every brief kind dispatches through the same run record.
func TestReviewDispatchRecordsEveryBriefKind(t *testing.T) {
	t.Parallel()
	root := dispatchInstance(t)
	writeReviewers(t, root, map[string]posemodel.ReviewerAdapter{
		"smoke": {Command: []string{"sh", "-c", "grep -q '## Surfaces to run' && echo decision: approved"}, Vendor: "test", Model: "smoke-1", Timeout: "30s", MaxRunsPerBundle: 3},
		"adj":   {Command: []string{"sh", "-c", "grep -q 'Independent adjudication' && echo decision: approved"}, Vendor: "test", Model: "adj-1", Timeout: "30s"},
	})
	for adapter, purpose := range map[string]string{"smoke": "smoke", "adj": "adjudicate"} {
		if code, out := runPose(t, root, "delegate", purpose, "spec:alpha", "--agent", adapter, "--reason", "regression control"); code != 0 || !strings.Contains(out, "delegate.purpose="+purpose) || !strings.Contains(out, "delegate.status=completed") {
			kind := purpose
			t.Fatalf("%s dispatch: %d %s", kind, code, out)
		}
	}
	runs, _ := posemodel.ReviewRuns(posemodel.Store{Root: root}).ListReviewRuns("")
	kinds := map[string]bool{}
	for _, run := range runs {
		kinds[run.Kind] = true
	}
	if len(runs) != 2 || !kinds["smoke"] || !kinds["adjudication"] {
		t.Fatalf("runs: %+v", runs)
	}
}

// R4: the timeout holds when the adapter's child keeps running and holds its
// output — the shape of codex exec and claude -p (found in review).
func TestReviewDispatchTimeoutKillsTheAdaptersChildren(t *testing.T) {
	t.Parallel()
	root := dispatchInstance(t)
	writeReviewers(t, root, map[string]posemodel.ReviewerAdapter{
		"spawner": {Command: []string{"sh", "-c", "cat >/dev/null; sleep 30; true"}, Vendor: "test", Model: "spawn-1", Timeout: "300ms"},
	})
	start := time.Now()
	code, out := runPose(t, root, "delegate", "review", "spec:alpha", "--agent", "spawner", "--reason", "regression control")
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Fatalf("the timeout did not hold: %s", elapsed)
	}
	if code == 0 || !strings.Contains(out, "delegate.status=interrupted") || !strings.Contains(out, "timeout") {
		t.Fatalf("spawner: %d %s", code, out)
	}
}

// R4: a run that exits 0 leaving a child on its output completes, and a run
// that renames sealed content into derived state fails (found in review).
func TestReviewDispatchJudgesTheRunNotItsLeftovers(t *testing.T) {
	// The lingering child holds the pipes until the grace releases them;
	// the run's verdict does not depend on how long that is.
	saved := posemodel.AdapterPipeGrace
	posemodel.AdapterPipeGrace = 200 * time.Millisecond
	t.Cleanup(func() { posemodel.AdapterPipeGrace = saved })
	root := dispatchInstance(t)
	writeReviewers(t, root, map[string]posemodel.ReviewerAdapter{
		"lingers": {Command: []string{"sh", "-c", "cat >/dev/null; echo decision: approved; sleep 8 & exit 0"}, Vendor: "test", Model: "linger-1", Timeout: "60s"},
		"mover":   {Command: []string{"sh", "-c", "cat >/dev/null; mkdir -p .pose/state && git mv pose-mcp/lib.go .pose/state/lib.go"}, Vendor: "test", Model: "move-1", Timeout: "30s"},
	})
	if code, out := runPose(t, root, "delegate", "review", "spec:alpha", "--agent", "lingers", "--reason", "regression control"); code != 0 || !strings.Contains(out, "delegate.status=completed") {
		t.Fatalf("a finished run with a lingering child: %d %s", code, out)
	}
	if code, out := runPose(t, root, "delegate", "review", "spec:alpha", "--agent", "mover", "--reason", "regression control"); code == 0 || !strings.Contains(out, "delegate.status=failed") || !strings.Contains(out, "pose-mcp/lib.go") {
		t.Fatalf("a rename out of the sealed content: %d %s", code, out)
	}
}
