package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

type batchDoc struct {
	Batch      reviewBatch `json:"batch"`
	NextAction string      `json:"next_action"`
	Error      string      `json:"error"`
}

func runBatch(t *testing.T, root string, args ...string) (int, batchDoc, string) {
	t.Helper()
	code, out, errOut := runPoseSplit(t, root, append(append([]string{"review", "batch"}, args...), "--json")...)
	var doc batchDoc
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("batch %v: %v\n%s\n%s", args, err, out, errOut)
	}
	return code, doc, out + errOut
}

// batchInstance is the group fixture with what a real batch reads committed:
// a validation matrix, a delegation policy with a signing issuer, and the
// test beta's trace cites. alpha has no attributed change set, so its seal
// is refused and the batch says why.
func batchInstance(t *testing.T, limitFile string, findings ...string) string {
	t.Helper()
	root := groupInstance(t)
	withCommitIdentity(t, root)
	writeCloseoutCLIFile(t, root, ".pose/indexes/validation-matrix.json", `{"defaults":{"mode":"strict"},"stacks":{"go":{"checks":[{"name":"ok","program":"true","severity":"required"}]}}}`)
	policy := map[string]any{"schema_version": 2, "enabled": true, "adopted_at": "2026-08-02", "profiles": map[string]string{"spec": "spec-closeout@1"}, "review_bundles": true, "review_bundles_adopted_at": "2026-08-14", "delegated_review": true, "reviewer_independence": map[string]string{"spec": "different-actor"}, "authority_project": "proj.fixture", "authority_audience": "fixture-audience", "trusted_attestation_issuers": []string{fixtureIssuerKey.Pin()}, "accepted_risk_severities": []string{"low"}}
	raw, _ := json.Marshal(policy)
	writeCloseoutCLIFile(t, root, ".pose/policy/review.json", string(raw))
	writeDelegation(t, root, strings.Replace(delegationPolicy(approvingBatchAgent("approver", limitFile, findings...)), `"purposes"`, `"provenance": {"trust": "executor-attested"}, "conclusions": {"issuer": "fixture-executor"}, "purposes"`, 1))
	writeCloseoutCLIFile(t, root, "pose-mcp/fixture_test.go", "package posemcp\n\nimport \"testing\"\n\nfunc TestFixture(t *testing.T) {}\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "batch fixture", "-m", "POSE-Spec: batchspec")
	return root
}

func batchLog(t *testing.T, dir string, n int) []string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "log", "--format=%s|%(trailers:key=POSE-Spec,valueonly,separator=)", "-"+fmt.Sprint(n)).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n")
}

// Specs pose-review-batch-prepares-in-a-worktree and
// pose-review-batch-runs-and-closes: one validation and the seals at the
// batch head in a worktree beside the repository, each record committed in
// order, the approval closed at once, and the batch brought back without
// rewriting anything.
func TestTheEngineRunsAReviewBatch(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	base := groupGit(t, root, "rev-parse", "HEAD")
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	b := doc.Batch
	if code != 0 || b.State != "open" || b.Head == "" {
		t.Fatalf("prepare: %d %s", code, out)
	}
	if strings.HasPrefix(b.Worktree, root+string(filepath.Separator)) {
		t.Fatalf("R1: the worktree is inside the repository: %s", b.Worktree)
	}
	if a, bt := b.scope("alpha"), b.scope("beta"); a == nil || a.State != batchFailed || !strings.Contains(a.Reason, "POSE-Spec: alpha") || bt == nil || bt.State != batchSealed || bt.Bundle == "" || bt.Group == "" {
		t.Fatalf("R2: scopes %+v", b.Scopes)
	}
	// The results are committed, then the index regenerated once from that
	// commit (spec pose-review-batch-prepare-reuses-and-parallelizes R2).
	if log := batchLog(t, b.Worktree, 3); log[0] != "chore(pose): seal the batch review bundles|batchspec" || log[1] != "chore(pose): regenerate indexes after the batch validation|batchspec" || log[2] != "chore(pose): record the batch validation at the batch head|batchspec" {
		t.Fatalf("R1: the preparation commits are %q", log)
	}
	if groupGit(t, root, "rev-parse", "HEAD") != base || groupGit(t, root, "status", "--porcelain") != "" {
		t.Fatal("R1: the preparation touched the origin's worktree")
	}
	// The batch validation is kept for the next preparation to carry (spec
	// pose-review-batch-prepare-reuses-and-parallelizes R1).
	if dir, err := validationCheckout(root).CacheDir(); err != nil {
		t.Fatal(err)
	} else if entries, err := os.ReadDir(dir); err != nil || len(entries) == 0 {
		t.Fatalf("R1: the batch validation was not kept for carry: %v", err)
	}
	if code, doc, _ := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code == 0 || !strings.Contains(doc.Error, "still open") {
		t.Fatalf("R4: a second prepare was not refused: %d %+v", code, doc)
	}
	code, doc, out = runBatch(t, root, "run", "--agent", "approver")
	if code != 0 || doc.Batch.scope("beta").State != batchClosed {
		t.Fatalf("run: %d %s", code, out)
	}
	// The index regenerated after the close is committed under POSE-Index
	// and no spec (ADR 2026-12-15-an-index-commit-carries-pose-index-not-a-spec).
	log := batchLog(t, b.Worktree, 3)
	if log[0] != "chore(pose): index after closing spec:beta|" || log[1] != "chore(pose): close beta|beta" || log[2] != "chore(pose): record the batch review of spec:beta|batchspec" {
		t.Fatalf("R3/R4: the records and the close were committed as %q", log)
	}
	if code, out, _ := runPoseSplit(t, root, "review", "batch", "status"); code != 0 || !strings.Contains(out, "review_batch.scope.beta=closed") || !strings.Contains(out, "review_batch.next_action=") {
		t.Fatalf("R5: status: %d %s", code, out)
	}
	// Batch round 25: the checkpoint a stopped close left does not hold the
	// finish back.
	checkpoint := filepath.Join(b.Worktree, filepath.FromSlash(posemodel.InstanceRel(b.Worktree, "closeout-plans")), "spec-other.json")
	if err := os.MkdirAll(filepath.Dir(checkpoint), 0o755); err != nil {
		t.Fatal(err)
	}
	// A checkpoint the engine reads as its own (batch round 28, N702).
	_ = checkpoint
	writeOwnCheckpoint(t, b.Worktree, "other")
	code, doc, out = runBatch(t, root, "finish")
	if code != 0 || doc.Batch.State != "finished" {
		t.Fatalf("finish: %d %s", code, out)
	}
	if _, err := exec.Command("git", "-C", root, "merge-base", "--is-ancestor", base, "HEAD").Output(); err != nil {
		t.Fatal("R4: the finish rewrote the origin's history")
	}
	if !strings.Contains(groupGit(t, root, "log", "--format=%s", "-3"), "chore(pose): close beta") {
		t.Fatal("R4: the close did not reach the origin")
	}
	if _, err := os.Stat(b.Worktree); !os.IsNotExist(err) || strings.Contains(groupGit(t, root, "branch", "--list"), b.Branch) {
		t.Fatal("R4: the worktree or the branch survived the finish")
	}
	if code, _, _ := runBatch(t, root, "status"); code == 0 {
		t.Fatal("a finished batch is still reported open")
	}
}

// R1, R2 and R6 of pose-review-batch-runs-and-closes: a usage limit stops the
// batch with the reset; the next run resumes the interrupted run in its
// session before anything else, and --now does so before the reset.
func TestABatchStopsAtTheLimitAndResumesFirst(t *testing.T) {
	t.Parallel()
	limit := filepath.Join(t.TempDir(), "limited")
	if err := os.WriteFile(limit, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	root := batchInstance(t, limit)
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver")
	beta := doc.Batch.scope("beta")
	if code != 0 || beta.State != batchInterrupted || beta.ResetAt == "" || !strings.Contains(doc.NextAction, "--now") {
		t.Fatalf("R2: the limit did not stop the batch with its reset: %d %s", code, out)
	}
	interrupted := beta.Run
	if code, doc, out := runBatch(t, root, "finish"); code == 0 || !strings.Contains(doc.Error, "beta (interrupted)") {
		t.Fatalf("finish dropped an interrupted run's session: %d %s", code, out)
	}
	if code, doc, _ := runBatch(t, root, "run", "--agent", "approver"); code != 0 || doc.Batch.scope("beta").Run != interrupted {
		t.Fatalf("R6: a run before the reset dispatched without --now: %+v", doc.Batch.Scopes)
	}
	if err := os.Remove(limit); err != nil {
		t.Fatal(err)
	}
	code, doc, out = runBatch(t, root, "run", "--agent", "approver", "--now")
	beta = doc.Batch.scope("beta")
	if code != 0 || beta.State != batchClosed || beta.Run == interrupted {
		t.Fatalf("R1/R6: the interrupted run was not resumed and closed: %d %s", code, out)
	}
	runs, _ := posemodel.ReviewRuns(posemodel.Store{Root: doc.Batch.Worktree}).ListReviewRuns("")
	for _, r := range runs {
		if r.RunID == beta.Run && r.Resumes != interrupted {
			t.Fatalf("R1: the closing run %s does not resume %s: it was a new dispatch", r.RunID, interrupted)
		}
	}
}

// approvingBatchAgent approves every review, citing the first sealed
// evidence of its brief for the one criterion. While limitFile exists, a
// first dispatch stops at a usage limit two days ahead, after naming its
// session; a resume goes through.
func approvingBatchAgent(name, limitFile string, findings ...string) string {
	script := approvingBatchScript(limitFile, findings...)
	argv, _ := json.Marshal([]string{"sh", "-c", script, "x"})
	resume, _ := json.Marshal([]string{"sh", "-c", script, "x", "{session}"})
	return `"` + name + `": {"vendor": "anthropic", "model": "review-model", "executor": "agent:reviewer", "timeout": "30s",
      "commands": {"read": ` + string(argv) + `},
      "session": {"pattern": "session: (\\S+)"},
      "limit": {"exit_codes": [75]},
      "resume": {"command": ` + string(resume) + `}}`
}

// approvingBatchScript is the shell script of the approving fixture agent.
func approvingBatchScript(limitFile string, findings ...string) string {
	listed := "[" + strings.Join(findings, ",") + "]"
	fence := "```"
	draft := `{"schema":"pose.review.draft/v1","decision":"approved","findings":` + listed + `,"sweep":"the whole change","criteria":[{"id":"correctness","disposition":"passed","evidence":"%s","rationale":"reviewed"}]}`
	limit := ""
	if limitFile != "" {
		later := time.Now().Add(48 * time.Hour).Format("Jan 2, 2006 3:04 PM")
		limit = `[ -f '` + limitFile + `' ] && { echo 'usage limit reached; try again at ` + later + `.'; exit 75; }; `
	}
	script := `in=$(cat); echo "session: batch-sess-01"; ` + limit + `ev=$(printf '%s\n' "$in" | sed -n '/^## Sealed evidence/,$p' | grep -m1 '^- ' | cut -d' ' -f2); ` +
		`printf '%s\n' 'decision: approved' '` + fence + `pose-draft'; printf '` + draft + `\n' "$ev"; printf '%s\n' '` + fence + `'`
	return script
}

// R3: the batch lists each conclusion's follow-ups, to be judged on merit.
func TestABatchListsTheFollowUps(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "", `{"id":"F1","severity":"low","disposition":"follow-up","file":"pose-mcp/beta.go","line":1,"summary":"name the package after its role","action":"rename it","owner":"@pose-maintainers","review_by":"2027-01-31"}`)
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	if code, _, out := runBatch(t, root, "run", "--agent", "approver"); code != 0 {
		t.Fatalf("run: %s", out)
	}
	code, out, _ := runPoseSplit(t, root, "review", "batch", "status")
	if code != 0 || !strings.Contains(out, "review_batch.follow_up.beta=F1 low pose-mcp/beta.go:1 — name the package after its role [no decision]") || !strings.Contains(out, "review_batch.follow_up_guidance=") {
		t.Fatalf("the follow-up is not listed: %d %s", code, out)
	}
	// Batch round 14, runs F10: JSON carries the guidance too.
	_, jsonOut, _ := runPoseSplit(t, root, "review", "batch", "status", "--json")
	if !strings.Contains(jsonOut, `"follow_up_guidance"`) {
		t.Fatalf("the JSON status omits the merit guidance: %s", jsonOut)
	}
}

// A new batch's validation supersedes every interrupted run's bundle: the
// prepare refuses while one can still resume, and seals it anew only when
// told to (batch round 14).
func TestAPrepareKeepsAResumableRunUnlessToldOtherwise(t *testing.T) {
	t.Parallel()
	limit := filepath.Join(t.TempDir(), "limited")
	if err := os.WriteFile(limit, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	root := batchInstance(t, limit)
	// A module the matrix checks, so the carried validation holds a check
	// it reuses (batch round 32, Proof4).
	writeCloseoutCLIFile(t, root, "pose-mcp/go.mod", "module posemcp\n\ngo 1.22\n")
	// The canonical result is declared, so the batch can carry it.
	if err := os.WriteFile(filepath.Join(root, ".pose/policy/delivery.json"), []byte(`{"schema_version":1,"enabled":true,"results_path":".pose/results/delivery-validation.json"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "delivery policy", "-m", "POSE-Spec: batchspec")
	runPoseSplit(t, root, "validate", "--strict", "--json-out", ".pose/results/delivery-validation.json")
	runPoseSplit(t, root, "index")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "index", "-m", "POSE-Spec: batchspec")
	if code, out, errOut := runPoseSplit(t, root, "review", "bundle", "spec:beta", "--seal", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("seal: %s %s", out, errOut)
	}
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "seal", "-m", "POSE-Spec: batchspec")
	_, dout, derr := runPoseSplit(t, root, "delegate", "review", "spec:beta", "--agent", "approver", "--reason", "fixture", "--batch-head")
	dout += derr
	runs, _ := posemodel.ReviewRuns(posemodel.Store{Root: root}).ListReviewRuns("")
	run := resumableRun(runs, "spec:beta")
	if run == nil || !canResume(posemodel.DispatchPlans(posemodel.Store{Root: root}), run.RunID) {
		t.Fatalf("the fixture run is not resumable: %s", dout)
	}
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	if code == 0 || !strings.Contains(doc.Error, "can still resume") || !strings.Contains(doc.Error, run.RunID) {
		t.Fatalf("a resumable run did not hold the prepare: %d %s", code, out)
	}
	if code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model", "--supersede-interrupted"); code != 0 || doc.Batch.State != "open" {
		t.Fatalf("--supersede-interrupted did not prepare: %d %s", code, out)
	} else if !strings.Contains(out, "offering the validation kept at") {
		// The whole validation run at an ancestor seeds the batch's, which
		// carries what the change since did not touch (spec
		// pose-review-batch-prepare-reuses-and-parallelizes R1).
		t.Fatalf("R1: the prepare did not offer the kept validation: %s", out)
	} else {
		// The hint is an offer; the results say the carry was used (batch
		// round 29, CarrySignal).
		// The committed results, not the working copy, carry at least one
		// check (batch round 32, Proof4).
		committed, err := exec.Command("git", "-C", doc.Batch.Worktree, "show", "HEAD:.pose/results/delivery-validation.json").Output()
		raw := committed
		var results struct {
			Carry *struct {
				Used bool `json:"used"`
			} `json:"carry"`
			Checks []struct {
				CarriedFrom string `json:"carried_from"`
			} `json:"checks"`
		}
		if err != nil || json.Unmarshal(raw, &results) != nil || results.Carry == nil || !results.Carry.Used {
			t.Fatalf("CarrySignal: the batch validation did not use the carry: %v %.600s", err, raw)
		}
		carried := 0
		for _, c := range results.Checks {
			if c.CarriedFrom != "" {
				carried++
			}
		}
		if carried == 0 {
			t.Fatalf("Proof4: the committed validation carried no check: %s", raw)
		}
	}
}

// Batch round 14, F01/F02: one batch writer at a time per repository.
func TestABatchWriterHoldsTheBatchLock(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	release, err := lockBatches(root)
	if err != nil {
		t.Fatal(err)
	}
	code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	release()
	if code == 0 || !strings.Contains(out, "holds the batch lock") {
		t.Fatalf("a prepare ran while another writer held the lock: %d %s", code, out)
	}
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("the released lock still held the prepare: %s", out)
	}
}

// Batch round 14, F03; round 20, BP203: a batch step commits only the
// outputs it declares: a change elsewhere, inside the instance or not, is
// refused with nothing committed, and a step does not start over changes
// no step produced.
func TestABatchStepCommitsOnlyItsOutputs(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	outputs := batchStepOutputs(root, ".pose/results/x.json", "indexes/")
	writeCloseoutCLIFile(t, root, ".pose/results/x.json", "{}")
	writeCloseoutCLIFile(t, root, "pose-mcp/stray.go", "package posemcp\n")
	writeCloseoutCLIFile(t, root, ".pose/specs/stray.md", "x\n")
	if err := requireCleanStep(root, "a step"); err == nil {
		t.Fatal("BP203: a step started over changes no step produced")
	}
	commit, err := commitStepUnder(root, "step", "batchspec", outputs)
	if err == nil || commit != "" || !strings.Contains(err.Error(), "pose-mcp/stray.go") || !strings.Contains(err.Error(), ".pose/specs/stray.md") {
		t.Fatalf("BP203: a change the step does not produce was committed: %q %v", commit, err)
	}
	for _, p := range []string{"pose-mcp/stray.go", ".pose/specs/stray.md"} {
		if err := os.Remove(filepath.Join(root, p)); err != nil {
			t.Fatal(err)
		}
	}
	if commit, err := commitStepUnder(root, "step", "batchspec", outputs); err != nil || commit == "" {
		t.Fatalf("the step's output was not committed: %q %v", commit, err)
	}
	if err := requireCleanStep(root, "a step"); err != nil {
		t.Fatal(err)
	}
}

// Batch round 14: group names stay slugs the delegate accepts, also for a
// recorded batch (prepares F09); a malformed trailer is refused before any
// effect (prepares F10).
func TestABatchNamesGroupsTheDelegateAccepts(t *testing.T) {
	t.Parallel()
	long := "pose-check-strict-remaining-cost-measured-and-then-some"
	name := batchGroupName("resealed", "20261208T000559-2da296b3", long)
	if err := posemodel.ValidateReviewGroupName(name); err != nil || name != batchGroupName("resealed", "20261208T000559-2da296b3", long) {
		t.Fatalf("F09: %q: %v (or not deterministic)", name, err)
	}
	b := &reviewBatch{ID: "20261208T000559-2da296b3", Groups: []reviewBatchGroup{{Name: "resealed-20261208T000559-2da296b3-" + long, Members: []string{long}}}, Scopes: []reviewBatchScope{{Slug: long, Group: "resealed-20261208T000559-2da296b3-" + long}}}
	boundGroupNames(b)
	if b.Groups[0].Name != name || b.Scopes[0].Group != name {
		t.Fatalf("F09: a recorded group was not renamed with its member: %+v", b)
	}
	root := batchInstance(t, "")
	if code, out, errOut := runPoseSplit(t, root, "review", "batch", "prepare", "--trailer", "bad slug\nPOSE-Spec: other", "--lead", "openai/implementation-model"); code == 0 || !strings.Contains(out+errOut, "invalid spec slug") {
		t.Fatalf("F10: a malformed trailer was accepted: %d %s %s", code, out, errOut)
	}
}

// Spec pose-review-batch-asks-a-disposition-per-follow-up: an approval with
// follow-ups waits for a decision on each before it closes (R3); the batch
// asks for the triage (R1) and finish refuses without it (R5); a wait is
// recorded under the batch's trailer and never edits the spec (R2); a
// follow-up chosen to fix sends the scope back for the next round (R3, R4).
func TestABatchAsksADecisionPerFollowUp(t *testing.T) {
	t.Parallel()
	f1 := `{"id":"F1","severity":"low","disposition":"follow-up","file":"pose-mcp/beta.go","line":1,"summary":"name the package after its role","action":"rename it","owner":"@pose-maintainers","review_by":"2027-01-31"}`
	f2 := `{"id":"F2","severity":"low","disposition":"follow-up","summary":"bound the read","action":"bound it","owner":"@pose-maintainers","review_by":"2027-01-31"}`
	for _, tc := range []struct {
		name   string
		second string
		state  string
	}{{"wait closes", "wait", batchClosed}, {"fix goes back", "fix", batchChangesRequested}} {
		t.Run(tc.name, func(t *testing.T) {
			root := batchInstance(t, "", f1, f2)
			if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
				t.Fatalf("prepare: %s", out)
			}
			code, doc, out := runBatch(t, root, "run", "--agent", "approver")
			beta := doc.Batch.scope("beta")
			if code != 0 || beta.State != batchApproved || len(beta.undecided()) != 2 || !strings.Contains(beta.Reason, "pose review batch triage beta") {
				t.Fatalf("R3: an approval with undecided follow-ups was not held: %d %s", code, out)
			}
			if !strings.Contains(doc.NextAction, "beta F1, beta F2") || !strings.Contains(doc.NextAction, "whatever its severity") {
				t.Fatalf("R1: the next action does not ask for the triage: %s", doc.NextAction)
			}
			if code, doc, _ := runBatch(t, root, "finish"); code == 0 || !strings.Contains(doc.Error, "2 follow-up(s) have no decision") {
				t.Fatalf("R5: finish did not refuse: %d %+v", code, doc.Error)
			}
			if code, _, _ := runPoseSplit(t, root, "review", "batch", "triage", "beta", "F1", "wait"); code == 0 {
				t.Fatal("R2: a decision without a reason was recorded")
			}
			wt := doc.Batch.Worktree
			spec := groupGit(t, wt, "log", "-1", "--format=%H", "--", ".pose/specs")
			code, doc, out = runBatch(t, root, "triage", "beta", "F1", "wait", "--reason", "a rename across packages is its own change")
			if code != 0 || doc.Batch.scope("beta").State != batchApproved {
				t.Fatalf("R3: one decision of two moved the scope: %d %s", code, out)
			}
			if log := batchLog(t, wt, 1); log[0] != "chore(pose): record the triage of spec:beta follow-up F1|batchspec" {
				t.Fatalf("R2: the decision was committed as %q", log)
			}
			if groupGit(t, wt, "log", "-1", "--format=%H", "--", ".pose/specs") != spec {
				t.Fatal("R2: the triage edited a spec")
			}
			// Batch round 24, asks-disposition N604: a decision reason is
			// escaped where the status prints it.
			if code, _, _ := runPoseSplit(t, root, "review", "batch", "triage", "beta", "F1", "wait", "--reason", "its own change\x1b[31m\nforged: line"); code != 0 {
				t.Fatal("the amended reason was refused")
			}
			if _, sout, _ := runPoseSplit(t, root, "review", "batch", "status"); strings.Contains(sout, "\x1b") || strings.Contains(sout, "\nforged") || !strings.Contains(sout, `\x1b[31m\nforged`) {
				t.Fatalf("N604: the decision reason was printed raw: %q", sout)
			}
			code, doc, out = runBatch(t, root, "triage", "beta", "F2", tc.second, "--reason", "small and in scope")
			if code != 0 || doc.Batch.scope("beta").State != tc.state {
				t.Fatalf("R3: after both decisions beta is not %s: %d %s", tc.state, code, out)
			}
			raw, err := os.ReadFile(filepath.Join(wt, triageRecordRel(wt, "beta", doc.Batch.scope("beta").Run)))
			if err != nil || !strings.Contains(string(raw), `"disposition": "wait"`) || !strings.Contains(string(raw), `"disposition": "`+tc.second+`"`) {
				t.Fatalf("R2: the triage record: %v %s", err, raw)
			}
			if tc.second == "fix" && !strings.Contains(doc.NextAction, "beta (follow-ups chosen to fix F2)") {
				t.Fatalf("R4: the correction list misses the follow-up chosen to fix: %s", doc.NextAction)
			}
			// Batch round 15, triage F05: amending the only fix to wait brings
			// the approval back, and it closes.
			if tc.second == "fix" {
				code, doc, out = runBatch(t, root, "triage", "beta", "F2", "wait", "--reason", "reconsidered: its own change")
				if code != 0 || doc.Batch.scope("beta").State != batchClosed {
					t.Fatalf("F05: the amended approval did not close: %d %s", code, out)
				}
			}
			if code, doc, out := runBatch(t, root, "finish"); code != 0 || doc.Batch.State != "finished" {
				t.Fatalf("finish after the triage: %d %s", code, out)
			}
		})
	}
}

// Batch round 14, runs F04: a resume that fails says why in the batch, and
// the scope is not reported as settled. Here the failure is the resumed
// run's own; one that stops before any run is recorded keeps the resume's
// exit and message in the scope's reason (runReviewBatch).
func TestABatchKeepsWhatAFailedResumeSaid(t *testing.T) {
	t.Parallel()
	limit := filepath.Join(t.TempDir(), "limited")
	if err := os.WriteFile(limit, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	root := batchInstance(t, limit)
	raw, err := os.ReadFile(filepath.Join(root, ".pose/policy/delegation.json"))
	if err != nil {
		t.Fatal(err)
	}
	var policy map[string]any
	if err := json.Unmarshal(raw, &policy); err != nil {
		t.Fatal(err)
	}
	agents := policy["agents"].(map[string]any)
	agent := agents["approver"].(map[string]any)
	agent["resume"] = map[string]any{"command": []string{"sh", "-c", "cat >/dev/null; echo 'the resume broke' >&2; exit 3", "x", "{session}"}}
	raw, _ = json.Marshal(policy)
	writeCloseoutCLIFile(t, root, ".pose/policy/delegation.json", string(raw))
	groupGit(t, root, "commit", "-qam", "a resume that breaks", "-m", "POSE-Spec: batchspec")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	if _, doc, out := runBatch(t, root, "run", "--agent", "approver"); doc.Batch.scope("beta").State != batchInterrupted {
		t.Fatalf("the limit did not stop the batch: %s", out)
	}
	if err := os.Remove(limit); err != nil {
		t.Fatal(err)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "approver", "--now")
	beta := doc.Batch.scope("beta")
	if beta.State == batchClosed || beta.State == batchApproved || beta.Reason == "" {
		t.Fatalf("a failed resume left no reason: %+v\n%s", beta, out)
	}
	t.Logf("state %s: %s", beta.State, beta.Reason)
}

// Batch round 14, prepares F06: a finish that merged and removed the
// worktree, then stopped before deleting the branch and recording the
// batch, is completed by the next finish.
func TestAFinishStoppedAfterTheWorktreeCompletes(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	if code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	b := doc.Batch
	if code, _, out := runBatch(t, root, "run", "--agent", "approver"); code != 0 {
		t.Fatalf("run: %s", out)
	}
	groupGit(t, root, "merge", "--no-edit", "-q", b.Branch)
	groupGit(t, root, "worktree", "remove", b.Worktree)
	code, doc, out = runBatch(t, root, "finish")
	if code != 0 || doc.Batch.State != "finished" {
		t.Fatalf("the stopped finish could not be completed: %d %s", code, out)
	}
	if branches := groupGit(t, root, "branch", "--list", b.Branch); branches != "" {
		t.Fatalf("the batch branch survived: %s", branches)
	}
}

// Batch round 14, prepares F04: a current approval is closed before the
// batch's validation supersedes the results it was given on.
func TestAPrepareClosesACurrentApprovalFirst(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	// A first batch approves beta, and its close is refused by a hook, so
	// the approval reaches the origin unclosed.
	hook := filepath.Join(root, ".git", "hooks", "commit-msg")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ngrep -q 'chore(pose): close' \"$1\" && exit 1\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("the fixture's approval was not left unclosed: %s", out)
	}
	// The stopped close's edits are discarded; its records are committed.
	groupGit(t, doc.Batch.Worktree, "checkout", "--", ".")
	// A plain finish keeps the pending close (batch round 16,
	// PendingCloseFinish); giving it up is explicit.
	if code, _, out := runBatch(t, root, "finish"); code == 0 || !strings.Contains(out, "its close pending") {
		t.Fatalf("a plain finish left a pending close behind: %d %s", code, out)
	}
	if code, _, out := runBatch(t, root, "finish", "--abandon"); code != 0 {
		t.Fatalf("finish: %s", out)
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	_ = out
	if beta := doc.Batch.scope("beta"); code != 0 || beta == nil || beta.State != batchClosed {
		t.Fatalf("the approved scope was not closed before the validation: %d %s", code, out)
	}
}

// Batch round 23, N501: a prepare does not close an approval whose
// follow-ups no batch decided.
func TestAPrepareDoesNotCloseAnApprovalWithUndecidedFollowUps(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "", `{"id":"F1","severity":"low","disposition":"follow-up","file":"pose-mcp/beta.go","line":1,"summary":"name the package after its role","action":"rename it","owner":"@pose-maintainers","review_by":"2027-01-31"}`)
	// A first batch approves beta, and its close is refused by a hook, so
	// the approval reaches the origin unclosed.
	hook := filepath.Join(root, ".git", "hooks", "commit-msg")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ngrep -q 'chore(pose): close' \"$1\" && exit 1\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("the fixture's approval was not left unclosed: %s", out)
	}
	// The stopped close's edits are discarded; its records are committed.
	groupGit(t, doc.Batch.Worktree, "checkout", "--", ".")
	// A plain finish keeps the pending close (batch round 16,
	// PendingCloseFinish); giving it up is explicit.
	if code, _, out := runBatch(t, root, "finish", "--abandon"); code != 0 {
		t.Fatalf("finish: %s", out)
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	_ = out
	// Batch round 27, N901: the approval comes into the batch with its run
	// and its undecided follow-ups, for triage; it is not closed before.
	beta := doc.Batch.scope("beta")
	if code != 0 || beta == nil || beta.State != batchApproved || beta.Run == "" || len(beta.Triage) != 1 || beta.Triage[0].ID != "F1" || !strings.Contains(beta.Reason, "follow-up(s) no batch decided") {
		t.Fatalf("N901: an approval with undecided follow-ups was not carried for triage: %d %+v", code, beta)
	}
	if _, sout, _ := runPoseSplit(t, root, "review", "batch", "status"); !strings.Contains(sout, "F1") {
		t.Fatalf("N901: status does not list the carried follow-up: %s", sout)
	}
	if code, _, out := runPoseSplit(t, root, "review", "batch", "triage", "beta", "F1", "wait", "--reason", "waits because the rename is cosmetic and the name is documented"); code != 0 {
		t.Fatalf("N901: the carried follow-up cannot be triaged: %s", out)
	}
	if _, doc, out := runBatch(t, root, "run", "--agent", "approver"); doc.Batch.scope("beta").State != batchClosed {
		t.Fatalf("N901: the triaged approval was not closed: %s", out)
	}
}

// Batch round 23, N501: an approval whose follow-ups an earlier batch
// decided to wait is closed by the next prepare.
func TestAPrepareClosesAnApprovalAnEarlierBatchTriaged(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "", `{"id":"F1","severity":"low","disposition":"follow-up","file":"pose-mcp/beta.go","line":1,"summary":"name the package after its role","action":"rename it","owner":"@pose-maintainers","review_by":"2027-01-31"}`)
	// A first batch approves beta, and its close is refused by a hook, so
	// the approval reaches the origin unclosed.
	hook := filepath.Join(root, ".git", "hooks", "commit-msg")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ngrep -q 'chore(pose): close' \"$1\" && exit 1\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("the fixture's approval was not left unclosed: %s", out)
	}
	if code, _, out := runBatch(t, root, "triage", "beta", "F1", "wait", "--reason", "waits: a rename is cosmetic"); code != 0 {
		t.Fatalf("triage: %s", out)
	}
	// The stopped close's edits are discarded; its records are committed.
	groupGit(t, doc.Batch.Worktree, "checkout", "--", ".")
	// A plain finish keeps the pending close (batch round 16,
	// PendingCloseFinish); giving it up is explicit.
	if code, _, out := runBatch(t, root, "finish", "--abandon"); code != 0 {
		t.Fatalf("finish: %s", out)
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	_ = out
	if beta := doc.Batch.scope("beta"); code != 0 || beta == nil || beta.State != batchClosed {
		t.Fatalf("N501: an approval an earlier batch triaged was not closed: %d %+v", code, beta)
	}
}

// A refused batch validation names the steps that failed.
func TestARefusedBatchValidationNamesItsSteps(t *testing.T) {
	t.Parallel()
	got := failedSteps("ok\n  test-engine-go: failed: --- FAIL: TestX (0.1s)\n244 step(s)")
	if !strings.Contains(got, "test-engine-go: failed: --- FAIL: TestX") {
		t.Fatalf("the failing step is not named: %q", got)
	}
	if got := failedSteps("  [x] install-journey fail 3.2s\n244 step(s)"); !strings.Contains(got, "install-journey") {
		t.Fatalf("a step reported as fail is not named: %q", got)
	}
}

// A reset already past is not announced as a limit (batch round 15: the
// next action said "limited until 12:46" at 13:30).
func TestABatchPastItsResetIsNotLimited(t *testing.T) {
	t.Parallel()
	b := &reviewBatch{State: "open", Scopes: []reviewBatchScope{{Slug: "a", State: batchInterrupted, Run: "rrn-1", ResetAt: time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)}}}
	if got := batchNextAction(b); strings.Contains(got, "limited until") || !strings.Contains(got, "`pose review batch run`") {
		t.Fatalf("a past reset still limits: %q", got)
	}
	b.Scopes[0].ResetAt = time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	if got := batchNextAction(b); !strings.Contains(got, "limited until") {
		t.Fatalf("a future reset does not limit: %q", got)
	}
}

// A member whose run was abandoned before it was recorded goes back to its
// group; a member whose run really failed stays failed (batch round 15).
func TestAnAbandonedRunReturnsItsMemberToTheGroup(t *testing.T) {
	t.Parallel()
	b := &reviewBatch{
		Scopes: []reviewBatchScope{{Slug: "a", State: batchFailed, Group: "g"}, {Slug: "b", State: batchFailed, Group: "g"}},
		Groups: []reviewBatchGroup{{Name: "g", Members: []string{"a", "b"}, Done: true}},
	}
	runs := []posemodel.ReviewRun{
		{RunID: "rrn-a", Scope: "spec:a", Group: "g", StartedAt: "2026-12-08T13:00:00Z", Status: "failed", Failure: posemodel.DelegationAbandonedCause + " (stalled)"},
		{RunID: "rrn-b", Scope: "spec:b", Group: "g", StartedAt: "2026-12-08T13:00:00Z", Status: "failed", Failure: "exit status 1"},
	}
	requeueAbandoned(b, runs)
	if b.Scopes[0].State != batchNotStarted || b.Groups[0].Done {
		t.Fatalf("the abandoned member was not requeued: %+v %+v", b.Scopes[0], b.Groups[0])
	}
	if b.Scopes[1].State != batchFailed {
		t.Fatalf("a real failure was requeued: %+v", b.Scopes[1])
	}
}

// Batch round 15, triage F03 and F09: a stale copy of the batch keeps the
// decisions already committed, and triage writes only on the batch branch.
func TestATriageKeepsCommittedDecisionsAndItsBranch(t *testing.T) {
	t.Parallel()
	f1 := `{"id":"F1","severity":"low","disposition":"follow-up","summary":"one","action":"a","owner":"@pose-maintainers","review_by":"2027-01-31"}`
	f2 := `{"id":"F2","severity":"low","disposition":"follow-up","summary":"two","action":"b","owner":"@pose-maintainers","review_by":"2027-01-31"}`
	f3 := `{"id":"F3","severity":"low","disposition":"follow-up","summary":"three","action":"c","owner":"@pose-maintainers","review_by":"2027-01-31"}`
	root := batchInstance(t, "", f1, f2, f3)
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	if code, _, out := runBatch(t, root, "run", "--agent", "approver"); code != 0 {
		t.Fatalf("run: %s", out)
	}
	stale, err := loadOpenBatch(root)
	if err != nil || stale == nil {
		t.Fatal(stale, err)
	}
	if code, _, out := runBatch(t, root, "triage", "beta", "F1", "wait", "--reason", "first"); code != 0 {
		t.Fatalf("triage F1: %s", out)
	}
	// The saved batch is the copy from before F1 was decided.
	if err := saveBatch(root, stale); err != nil {
		t.Fatal(err)
	}
	code, doc, out := runBatch(t, root, "triage", "beta", "F2", "wait", "--reason", "second")
	if code != 0 {
		t.Fatalf("triage F2: %s", out)
	}
	wt := doc.Batch.Worktree
	raw, err := os.ReadFile(filepath.Join(wt, triageRecordRel(wt, "beta", doc.Batch.scope("beta").Run)))
	if err != nil || !strings.Contains(string(raw), `"reason": "first"`) {
		t.Fatalf("F03: the committed decision on F1 was lost: %v %s", err, raw)
	}
	groupGit(t, wt, "checkout", "-q", "--detach")
	if code, doc, _ := runBatch(t, root, "triage", "beta", "F3", "wait", "--reason", "third"); code == 0 || !strings.Contains(doc.Error, "is not on") {
		t.Fatalf("F09: a triage off the batch branch was recorded: %d %s", code, doc.Error)
	}
}

// Batch round 15, triage F01 and F02: the correction list carries the
// blockers, and follow-ups recorded before triage are not settled.
func TestTheCorrectionListNamesTheBlockers(t *testing.T) {
	t.Parallel()
	b := &reviewBatch{Scopes: []reviewBatchScope{{Slug: "a", State: batchChangesRequested, Blockers: []string{"N1 high — the read escapes"}}}}
	if got := fixList(b); len(got) != 1 || !strings.Contains(got[0], "N1 high — the read escapes") {
		t.Fatalf("F01: %v", got)
	}
	old := reviewBatchScope{Slug: "b", FollowUps: []string{"N2 low — x"}}
	if len(old.undecided()) == 0 {
		t.Fatal("F02: follow-ups without triage read as settled")
	}
}

// Batch round 16: a scope sealed again is its new group's member only, and
// sealing it again reuses that group instead of adding one per seal.
func TestAResealedScopeHasOneGroup(t *testing.T) {
	t.Parallel()
	b := &reviewBatch{Groups: []reviewBatchGroup{{Name: "g", Members: []string{"a"}, Done: true}}}
	s := &reviewBatchScope{Slug: "a"}
	if !memberOfGroup(s, "g") {
		t.Fatal("a scope of its prepared group is not a member")
	}
	s.Group = "resealed-a"
	if memberOfGroup(s, "g") || !memberOfGroup(s, "resealed-a") {
		t.Fatal("a resealed scope is still settled by its old group")
	}
	openGroup(b, "resealed-a", "a")
	b.Groups[1].Done = true
	openGroup(b, "resealed-a", "a")
	if len(b.Groups) != 2 || b.Groups[1].Done {
		t.Fatalf("sealing again added a group or left it done: %+v", b.Groups)
	}
}

// Batch round 16, BatchLedgerRecovery: a ledger the batch cannot read whole
// dispatches nothing.
func TestABatchDispatchesNothingOverAnUnreadableLedger(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, _ := runBatch(t, root, "status")
	dir := posemodel.InstancePath(doc.Batch.Worktree, ".pose/review-runs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rrn-0123456789abcdef.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if code == 0 || !strings.Contains(doc.Error, "dispatches nothing") {
		t.Fatalf("the batch ran over an unreadable ledger: %d %s", code, out)
	}
	runs, _, _ := posemodel.ReviewRuns(posemodel.Store{Root: doc.Batch.Worktree}).ReadReviewRuns("")
	if len(runs) != 0 {
		t.Fatalf("the batch dispatched %d run(s) over an unreadable ledger", len(runs))
	}
}

// Batch round 16, NonresumableUsageLimit: a usage limit with no session to
// resume stops the batch, and the member waits for the reset.
func TestAUsageLimitWithoutASessionStopsTheBatch(t *testing.T) {
	t.Parallel()
	limit := filepath.Join(t.TempDir(), "limited")
	if err := os.WriteFile(limit, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	root := batchInstance(t, limit)
	path := filepath.Join(root, ".pose/policy/delegation.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	i := strings.Index(text, `,
      "resume": {"command":`)
	j := strings.Index(text[i:], "}}")
	if i < 0 || j < 0 {
		t.Fatal("fixture: no resume declaration to remove")
	}
	text = text[:i] + text[i+j+1:]
	text = strings.Replace(text, `"session": {"pattern": "session: (\\S+)"},`, "", 1)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	groupGit(t, root, "commit", "-q", "-am", "no resume", "-m", "POSE-Spec: batchspec")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "approver")
	beta := doc.Batch.scope("beta")
	if beta.State != batchNotStarted || beta.ResetAt == "" {
		t.Fatalf("R2: a usage limit without a session did not leave the member waiting for its reset: %+v %s", beta, out)
	}
	before, _, _ := posemodel.ReviewRuns(posemodel.Store{Root: doc.Batch.Worktree}).ReadReviewRuns("")
	_, doc, _ = runBatch(t, root, "run", "--agent", "approver")
	after, _, _ := posemodel.ReviewRuns(posemodel.Store{Root: doc.Batch.Worktree}).ReadReviewRuns("")
	if len(after) != len(before) {
		t.Fatalf("R6: the member was dispatched again before its reset: %d runs, then %d", len(before), len(after))
	}
}

// Batch round 16, ResumePreflightClassification: a resume that cannot be
// planned for a reason other than a superseded bundle keeps the interrupted
// run and stops the batch with the reason; nothing is sealed again.
func TestAnUnplannableResumeIsReportedNotResealed(t *testing.T) {
	t.Parallel()
	limit := filepath.Join(t.TempDir(), "limited")
	if err := os.WriteFile(limit, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	root := batchInstance(t, limit)
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "approver")
	interrupted := doc.Batch.scope("beta").Run
	if doc.Batch.scope("beta").State != batchInterrupted {
		t.Fatalf("the limit did not stop the batch: %s", out)
	}
	path := filepath.Join(doc.Batch.Worktree, ".pose/policy/delegation.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var policy map[string]any
	if err := json.Unmarshal(raw, &policy); err != nil {
		t.Fatal(err)
	}
	delete(policy["agents"].(map[string]any)["approver"].(map[string]any), "resume")
	raw, _ = json.Marshal(policy)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver", "--now")
	beta := doc.Batch.scope("beta")
	if code == 0 || !strings.Contains(doc.Error, "cannot resume") || beta.State != batchInterrupted || beta.Run != interrupted {
		t.Fatalf("an unplannable resume was not reported with the run kept: %d %+v %s", code, beta, out)
	}
	for _, g := range doc.Batch.Groups {
		if strings.HasPrefix(g.Name, "resealed") {
			t.Fatalf("the scope was sealed again: %+v", doc.Batch.Groups)
		}
	}
}

// Batch round 16, DispatchResultBinding and GroupDiagnostics: a member is
// settled by the run the dispatch reported, and a member without one keeps
// what the dispatch said about it.
func TestAGroupMemberIsBoundToItsReportedRun(t *testing.T) {
	t.Parallel()
	doc := parseGroupDispatch(`{"schema":"pose.delegate.group/v1","members":[{"scope":"spec:a","exit":1,"status":"not-started","reason":"the batch-head preflight failed","error":"bundle stale"},{"scope":"spec:b","exit":0,"result":{"run":"rrn-0000000000000001"}}]}`)
	if got := doc.member("spec:a").diagnostic("group note"); !strings.Contains(got, "the batch-head preflight failed") || !strings.Contains(got, "bundle stale") || !strings.Contains(got, "exit 1") {
		t.Fatalf("GroupDiagnostics: the member's own diagnostic was lost: %q", got)
	}
	if doc.member("spec:b").Result.Run != "rrn-0000000000000001" {
		t.Fatal("the reported run was not read")
	}
	single := parseGroupDispatch(`{"scope":"spec:c","run":"rrn-0000000000000002","status":"completed"}`)
	if m := single.member("spec:c"); m == nil || m.Result.Run != "rrn-0000000000000002" {
		t.Fatalf("a group of one was not read: %+v", single)
	}
	wt := t.TempDir()
	b := &reviewBatch{}
	s := &reviewBatchScope{Slug: "b", State: batchSealed}
	if err := settleScopeRun(wt, b, s, "g", "", "rrn-0000000000000001"); err != nil {
		t.Fatal(err)
	}
	if s.State != batchFailed || !strings.Contains(s.Reason, "does not hold") {
		t.Fatalf("DispatchResultBinding: a reported run the ledger lacks settled the member: %+v", s)
	}
}

// Batch round 16, PendingCloseFinish: an approval whose close stopped is
// named by the next action and holds a plain finish.
func TestAPendingCloseHoldsTheFinish(t *testing.T) {
	t.Parallel()
	b := &reviewBatch{State: "open", Scopes: []reviewBatchScope{{Slug: "a", State: batchApproved}}, Groups: []reviewBatchGroup{{Name: "g", Members: []string{"a"}, Done: true}}}
	if action := batchNextAction(b); !strings.Contains(action, "closes the approved a") {
		t.Fatalf("the next action does not name the pending close: %q", action)
	}
}

// Batch round 16, RecordedDecision: a recorded approval the gate does not
// accept is reported with the gate's reason, not as changes requested.
func TestARecordedApprovalTheGateRefusesSaysWhy(t *testing.T) {
	t.Parallel()
	v := posemodel.ReviewBundleVerification{State: "stale", Blockers: []string{"the bundle is superseded"}}
	if state, reason := unapprovedState("approved", v); state != batchFailed || !strings.Contains(reason, "superseded") {
		t.Fatalf("a recorded approval was reported as %s: %q", state, reason)
	}
	if state, _ := unapprovedState("changes-requested", v); state != batchChangesRequested {
		t.Fatalf("a request for changes was reported as %s", state)
	}
}

// Batch round 16, CloseCommitRecovery: a close that transitioned the spec
// but whose commit failed is committed by the next run, not left approved.
func TestAStoppedCloseCommitIsRecovered(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	hook := filepath.Join(root, ".git", "hooks", "commit-msg")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ngrep -q 'chore(pose): close' \"$1\" && exit 1\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("the fixture's close commit was not refused: %s", out)
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	_, doc, out = runBatch(t, root, "run", "--agent", "approver")
	if beta := doc.Batch.scope("beta"); beta.State != batchClosed {
		t.Fatalf("the stopped close was not committed by the next run: %+v %s", beta, out)
	}
	if log := strings.Join(batchLog(t, doc.Batch.Worktree, 3), "\n"); !strings.Contains(log, "close") {
		t.Fatalf("no close commit in the batch worktree:\n%s", log)
	}
}

// Batch round 19, J07: two runs that leave the batch open with different
// members advanced are told apart.
func TestBatchActivityStateFollowsTheMembers(t *testing.T) {
	t.Parallel()
	a := &reviewBatch{ID: "b", State: "open", Scopes: []reviewBatchScope{{Slug: "x", State: batchSealed}, {Slug: "y", State: batchSealed}}}
	b := &reviewBatch{ID: "b", State: "open", Scopes: []reviewBatchScope{{Slug: "x", State: batchChangesRequested, Run: "rrn-1"}, {Slug: "y", State: batchSealed}}}
	if batchActivityState(a) == batchActivityState(b) {
		t.Fatal("J07: two batch states share one activity identity")
	}
}

// Batch round 20, BR307: what a stopped close left is committed only while
// its marker says HEAD has not moved; without the marker the changes are no
// step's, and the run refuses to close over them.
func TestAStoppedCloseWithoutItsMarkerIsNotCommitted(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	hook := filepath.Join(root, ".git", "hooks", "commit-msg")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ngrep -q 'chore(pose): close' \"$1\" && exit 1\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("the fixture's close commit was not refused: %s", out)
	}
	os.Remove(hook)
	marker, err := closingMarkerPath(doc.Batch.Worktree, "beta")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatalf("the close left no marker: %v", err)
	}
	_, doc, out = runBatch(t, root, "run", "--agent", "approver")
	if beta := doc.Batch.scope("beta"); beta.State == batchClosed || !strings.Contains(beta.Reason, "no batch step produced") {
		t.Fatalf("BR307: changes without a close marker were committed: %+v %s", beta, out)
	}
}

// Batch round 20, BP201: a prepare that stopped before its inventory was
// complete leaves a preparing batch; run and a plain finish refuse it, and
// finish --abandon removes it.
func TestAStoppedPrepareIsNotRun(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	b, err := loadOpenBatch(root)
	if err != nil || b == nil {
		t.Fatal(err)
	}
	b.State = batchPreparing
	if err := saveBatch(root, b); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"run", "--agent", "approver"}, {"finish"}, {"prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"}} {
		if code, _, out := runBatch(t, root, args...); code == 0 || !strings.Contains(out, "stopped while it was being prepared") {
			t.Fatalf("BP201: %v ran over a preparing batch: %d %s", args, code, out)
		}
	}
	// Batch round 26: a seal the stopped preparation left uncommitted does
	// not hold the abandon back.
	writeCloseoutCLIFile(t, b.Worktree, ".pose/review-bundles/rvb-left.json", "{}\n")
	if code, _, out := runBatch(t, root, "finish", "--abandon"); code != 0 {
		t.Fatalf("BP201: finish --abandon refused a preparing batch: %s", out)
	}
	if _, err := os.Stat(b.Worktree); !os.IsNotExist(err) || strings.Contains(groupGit(t, root, "branch", "--list"), b.Branch) {
		t.Fatal("the abandoned preparation left its worktree or branch")
	}
}

// Batch round 20: a close that stopped leaves its checkpoint; the next step
// starts over it and never commits it.
func TestACloseCheckpointIsNoStepsChange(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	writeOwnCheckpoint(t, root, "beta")
	if err := requireCleanStep(root, "a step"); err != nil {
		t.Fatalf("a stopped close's checkpoint held the next step: %v", err)
	}
	if commit, err := commitStepUnder(root, "a step", "batchspec", nil); err != nil || commit != "" {
		t.Fatalf("a stopped close's checkpoint was held against or committed by the step: %q %v", commit, err)
	}
	// Batch round 26: the validation runs over a clean worktree, or it binds
	// no spec's material.
	if err := cleanForValidation(root); err != nil {
		t.Fatal(err)
	}
	if paths, err := worktreeChanges(root); err != nil || len(paths) > 0 {
		t.Fatalf("the checkpoint was left for the validation: %v %v", paths, err)
	}
}

// Batch round 26, CloseRecoveryInventory5 and close-orders N706: the
// recovery of a stopped close commits only what a close writes; a change
// anywhere else commits nothing and leaves the scope approved.
func TestAStoppedCloseRecoveryCommitsOnlyTheClosesOutputs(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	hook := filepath.Join(root, ".git", "hooks", "commit-msg")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ngrep -q 'chore(pose): close' \"$1\" && exit 1\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("the fixture's close commit was not refused: %s", out)
	}
	os.Remove(hook)
	// The close transitioned the spec and stopped before its commit: the
	// next close finds it already satisfied and the recovery commits it.
	wt := doc.Batch.Worktree
	specPath := filepath.Join(wt, ".pose", "specs", "beta", "spec.md")
	raw, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	done := strings.Replace(strings.Replace(string(raw), "status: in-progress", "status: done", 1), "completed_at:\n", "completed_at: 2026-12-11\n", 1)
	if err := os.WriteFile(specPath, []byte(done), 0o644); err != nil {
		t.Fatal(err)
	}
	groupGit(t, wt, "add", "-A")
	groupGit(t, wt, "commit", "-q", "-m", "chore(pose): close spec:beta", "-m", "POSE-Spec: beta")
	marker, err := closingMarkerPath(wt, "beta")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte(groupGit(t, wt, "rev-parse", "HEAD")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeCloseoutCLIFile(t, wt, "pose-mcp/foreign.go", "package posemcp\n")
	_, doc, out = runBatch(t, root, "run", "--agent", "approver")
	beta := doc.Batch.scope("beta")
	if strings.Contains(groupGit(t, wt, "log", "--name-only", "--format=", "-3"), "foreign.go") {
		t.Fatalf("a change no close writes was committed: %s", beta.Reason)
	}
	if beta.State == batchClosed || !strings.Contains(beta.Reason, "no close writes") {
		t.Fatalf("the foreign change was not named and the scope left approved: %+v\n%s", beta, out)
	}
}

// Batch round 26, F06 and F04: a --parallel above the ceiling is refused
// before the run closes anything, and a serial run records one at a time.
func TestAParallelismAboveTheCeilingIsRefusedBeforeAnyStep(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	hook := filepath.Join(root, ".git", "hooks", "commit-msg")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ngrep -q 'chore(pose): close' \"$1\" && exit 1\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("the fixture's close commit was not refused: %s", out)
	}
	if doc.Batch.Parallel != 1 {
		t.Fatalf("F04: a serial run did not record its parallelism: %d", doc.Batch.Parallel)
	}
	os.Remove(hook)
	// Batch round 26, N38: an unknown level is refused before any step.
	if code, _, out := runPoseSplit(t, root, "review", "batch", "run", "--agent", "approver", "--independence", "vendr"); code == 0 || !strings.Contains(out, "takes vendor, model or session") {
		t.Fatalf("N38: an unknown --independence was accepted: %d %s", code, out)
	}
	if _, doc, _ := runBatch(t, root, "status"); doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("N38: the refused run closed beta: %+v", doc.Batch.scope("beta"))
	}
	// Batch round 30, N701: an empty --independence given explicitly is no
	// level, not the default.
	if code, _, out := runPoseSplit(t, root, "review", "batch", "run", "--agent", "approver", "--independence", ""); code == 0 || !strings.Contains(out, "takes vendor, model or session") {
		t.Fatalf("N701: an empty --independence ran with the default: %d %s", code, out)
	}
	// Batch round 27, N401: a level weaker than the default is refused at
	// entry, though the run would dispatch no new group.
	if code, _, out := runPoseSplit(t, root, "review", "batch", "run", "--agent", "approver", "--independence", "session"); code == 0 || !strings.Contains(out, "weaker than the project's default vendor") {
		t.Fatalf("N401: a weaker --independence was accepted: %d %s", code, out)
	}
	if _, doc, _ := runBatch(t, root, "status"); doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("N401: the refused run closed beta: %+v", doc.Batch.scope("beta"))
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver", "--parallel", "5")
	if code == 0 || !strings.Contains(out, "ceiling") {
		t.Fatalf("F06: --parallel above the ceiling was not refused: %d %s", code, out)
	}
	_, doc, _ = runBatch(t, root, "status")
	if doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("F06: the refused run closed beta first: %+v", doc.Batch.scope("beta"))
	}
}

// Batch round 26, asks-disposition N801: a follow-up decided fix outlives
// the batch; the next prepare neither closes the approval nor tells to
// record it as a follow-up.
func TestAFixDecisionOutlivesItsBatch(t *testing.T) {
	t.Parallel()
	f1 := `{"id":"F1","severity":"low","disposition":"follow-up","summary":"bound the read","action":"bound it","owner":"@pose-maintainers","review_by":"2027-01-31"}`
	root := batchInstance(t, "", f1)
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	if _, doc, out := runBatch(t, root, "run", "--agent", "approver"); doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("the fixture did not approve with a follow-up: %s", out)
	}
	if code, doc, out := runBatch(t, root, "triage", "beta", "F1", "fix", "--reason", "small and in scope"); code != 0 || doc.Batch.scope("beta").State != batchChangesRequested {
		t.Fatalf("the fix did not send beta back: %d %s", code, out)
	}
	if code, doc, out := runBatch(t, root, "finish"); code != 0 || doc.Batch.State != "finished" {
		t.Fatalf("finish: %d %s", code, out)
	}
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	beta := doc.Batch.scope("beta")
	if beta == nil {
		t.Fatalf("the second prepare does not list beta: %d %s", code, out)
	}
	if beta.State == batchClosed || beta.State == batchApproved || !strings.Contains(beta.Reason, "decided to fix F1") {
		t.Fatalf("N801: the fix decision was lost across batches: %+v", beta)
	}
}

// Batch round 26, FinishCheckpointAdmission5: a finish refused by its
// preflight leaves the batch worktree as it found it.
func TestARefusedFinishKeepsTheCloseCheckpoint(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	if code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	wt := doc.Batch.Worktree
	if _, doc, out := runBatch(t, root, "run", "--agent", "approver"); doc.Batch.scope("beta").State != batchClosed {
		t.Fatalf("the fixture did not close beta: %s", out)
	}
	checkpoint := filepath.Join(wt, filepath.FromSlash(posemodel.InstanceRel(wt, "closeout-plans")), "beta.json")
	if err := os.MkdirAll(filepath.Dir(checkpoint), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(checkpoint, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	groupGit(t, root, "checkout", "-q", "-b", "elsewhere")
	if code, _, out := runBatch(t, root, "finish"); code == 0 || !strings.Contains(out, "finish runs on") {
		t.Fatalf("the finish off its origin was not refused: %d %s", code, out)
	}
	if _, err := os.Stat(checkpoint); err != nil {
		t.Fatalf("FinishCheckpointAdmission5: a refused finish removed the checkpoint: %v", err)
	}
}

// Batch round 27, N602: with another change in the worktree, or a staged
// checkpoint, a finish removes nothing.
func TestAFinishOverOtherChangesKeepsTheCheckpoints(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	if code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	wt := doc.Batch.Worktree
	if _, doc, out := runBatch(t, root, "run", "--agent", "approver"); doc.Batch.scope("beta").State != batchClosed {
		t.Fatalf("the fixture did not close beta: %s", out)
	}
	dir := filepath.Join(wt, filepath.FromSlash(posemodel.InstanceRel(wt, "closeout-plans")))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	untracked, staged := filepath.Join(dir, "spec-beta.json"), filepath.Join(dir, "spec-gamma.json")
	for _, p := range []string{untracked, staged} {
		if err := os.WriteFile(p, []byte("{}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	groupGit(t, wt, "add", staged)
	if err := os.WriteFile(filepath.Join(wt, "operator-notes.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, out := runBatch(t, root, "finish"); code == 0 || !strings.Contains(out, "operator-notes.txt") {
		t.Fatalf("a finish over another change was not refused: %d %s", code, out)
	}
	if _, err := os.Stat(untracked); err != nil {
		t.Fatalf("N602: a refused finish removed a checkpoint: %v", err)
	}
	os.Remove(filepath.Join(wt, "operator-notes.txt"))
	// Batch round 28, N702: a staged checkpoint beside an untracked one
	// refuses too, and nothing is removed; a file named like a checkpoint
	// that the engine does not read as one is not proof of ownership.
	if err := discardCloseCheckpoints(wt); err == nil {
		t.Fatal("N702: a staged checkpoint did not refuse the cleanup")
	}
	if _, err := os.Stat(untracked); err != nil {
		t.Fatalf("N702: a refused cleanup removed a checkpoint: %v", err)
	}
	groupGit(t, wt, "rm", "-q", "--cached", staged)
	os.Remove(staged)
	if err := discardCloseCheckpoints(wt); err == nil {
		t.Fatal("N702: a forged checkpoint name was taken as the engine's")
	}
	if _, err := os.Stat(untracked); err != nil {
		t.Fatalf("N702: a forged checkpoint was removed: %v", err)
	}
	os.Remove(untracked)
	store := posemodel.Store{Root: wt}
	if err := posemodel.Checkpoints(store).WriteCloseoutCheckpoint(posemodel.CloseoutCheckpoint{SchemaVersion: posemodel.CloseoutCheckpointSchemaVersion, Scope: "spec:beta", StartedAt: "2026-12-12T00:00:00Z", PlanDigest: "sha256:" + strings.Repeat("0", 64)}); err != nil {
		t.Fatal(err)
	}
	if err := discardCloseCheckpoints(wt); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(untracked); err == nil {
		t.Fatal("the engine's own untracked checkpoint was kept")
	}
	// Batch round 30, N901: a tracked checkpoint whose deletion is staged,
	// with a valid one recreated in its place, is a change to report: the
	// recreated file is not removed.
	if err := posemodel.Checkpoints(store).WriteCloseoutCheckpoint(posemodel.CloseoutCheckpoint{SchemaVersion: posemodel.CloseoutCheckpointSchemaVersion, Scope: "spec:beta", StartedAt: "2026-12-12T00:00:00Z", PlanDigest: "sha256:" + strings.Repeat("0", 64)}); err != nil {
		t.Fatal(err)
	}
	groupGit(t, wt, "add", "-f", untracked)
	groupGit(t, wt, "commit", "-q", "-m", "a tracked checkpoint", "-m", "POSE-Spec: batchspec")
	groupGit(t, wt, "rm", "-q", "--cached", untracked)
	if err := discardCloseCheckpoints(wt); err == nil {
		t.Fatal("N901: a staged deletion with a recreated checkpoint was cleaned up")
	}
	if _, err := os.Stat(untracked); err != nil {
		t.Fatalf("N901: the recreated checkpoint was removed: %v", err)
	}
}

// A sibling no batch decided comes into the next batch beside the one chosen
// to fix: status and triage account for it, and the approval still does not
// close (batch round 28, Triage10MixedFix).
func TestAFixDecisionCarriesItsUndecidedSiblings(t *testing.T) {
	t.Parallel()
	f1 := `{"id":"F1","severity":"low","disposition":"follow-up","summary":"bound the read","action":"bound it","owner":"@pose-maintainers","review_by":"2027-01-31"}`
	f2 := `{"id":"F2","severity":"low","disposition":"follow-up","summary":"name the file","action":"name it","owner":"@pose-maintainers","review_by":"2027-01-31"}`
	root := batchInstance(t, "", f1, f2)
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	if _, doc, out := runBatch(t, root, "run", "--agent", "approver"); doc.Batch.scope("beta").State != batchApproved {
		t.Fatalf("the fixture did not approve with follow-ups: %s", out)
	}
	if code, _, out := runBatch(t, root, "triage", "beta", "F1", "fix", "--reason", "small and in scope"); code != 0 {
		t.Fatalf("triage: %d %s", code, out)
	}
	if code, doc, out := runBatch(t, root, "finish", "--abandon"); code != 0 || doc.Batch.State != "finished" {
		t.Fatalf("finish: %d %s", code, out)
	}
	code, doc, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model")
	beta := doc.Batch.scope("beta")
	if code != 0 || beta == nil {
		t.Fatalf("the second prepare does not list beta: %d %s", code, out)
	}
	open := beta.undecided()
	if len(open) != 1 || open[0] != "F2" || len(beta.toFix()) != 1 || beta.toFix()[0] != "F1" {
		t.Fatalf("Triage10MixedFix: the undecided sibling was not carried beside the fix: %+v", beta)
	}
	if code, doc, out := runBatch(t, root, "triage", "beta", "F2", "wait", "--reason", "scheduled for the next release"); code != 0 || doc.Batch.scope("beta").State == batchClosed {
		t.Fatalf("Triage10MixedFix: deciding the sibling closed an approval with a fix owed: %d %s", code, out)
	}
}

// writeOwnCheckpoint writes the closeout checkpoint the engine writes for
// spec:slug, which a cleanup verifies before removing it (batch round 28,
// N702).
func writeOwnCheckpoint(t *testing.T, root, slug string) {
	t.Helper()
	store := posemodel.Store{Root: root}
	if err := posemodel.Checkpoints(store).WriteCloseoutCheckpoint(posemodel.CloseoutCheckpoint{SchemaVersion: posemodel.CloseoutCheckpointSchemaVersion, Scope: "spec:" + slug, StartedAt: "2026-12-12T00:00:00Z", PlanDigest: "sha256:" + strings.Repeat("0", 64)}); err != nil {
		t.Fatal(err)
	}
}
