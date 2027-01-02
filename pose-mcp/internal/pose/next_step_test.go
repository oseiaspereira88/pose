package pose

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const tracedWorkBody = "---\nslug: work\nstatus: in-progress\npriority: 1\ncreated_at: 2026-09-27\n---\n\n# Spec: work\n\n## 2. Requirements\n\n- R1: One.\n- R2: Two.\n\n## 4. Tasks\n\n- [x] Implement\n- [ ] Review and closeout\n\n## 6. Validation\n\n### Execution log\n\nRan it.\n\n### Requirement trace\n\n- R1 [satisfied] test:One\n- R2 [satisfied] test:Two\n"

func TestNextWorkProgress(t *testing.T) {
	second := func(entry string) string {
		return strings.Replace(tracedWorkBody, "- R2 [satisfied] test:Two\n", entry, 1)
	}
	ticked := func(body string) string { return strings.Replace(body, "- [ ]", "- [x]", 1) }
	for name, tc := range map[string]struct {
		body string
		want workProgress
	}{
		"closeout task left":     {tracedWorkBody, workProgress{Done: true, TasksLeft: true}},
		"every task ticked":      {ticked(tracedWorkBody), workProgress{Done: true}},
		"deferral to a reason":   {ticked(second("- R2 [deferred-integration: native run missing] test:Two\n")), workProgress{Open: []string{"R2"}}},
		"deferral to a spec":     {ticked(second("- R2 [deferred-integration: spec:other] test:Two\n")), workProgress{Done: true}},
		"waived":                 {ticked(second("- R2 [waived: not needed]\n")), workProgress{Done: true}},
		"one entry missing":      {second(""), workProgress{Open: []string{"R2"}}},
		"only the trace is owed": {ticked(second("")), workProgress{Open: []string{"R2"}, Untraced: true}},
		"no tasks, traced":       {strings.Replace(tracedWorkBody, "- [x] Implement\n- [ ] Review and closeout\n", "", 1), workProgress{Done: true}},
		"no trace, tasks open":   {"## 2. Requirements\n- R1: x\n## 4. Tasks\n- [ ] one\n", workProgress{}},
		"no trace, tasks ticked": {"## 2. Requirements\n- R1: x\n## 4. Tasks\n- [x] one\n", workProgress{Done: true, Open: []string{"R1"}, Untraced: true}},
	} {
		if got := workProgressOf(tc.body); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}

// The queues split on the trace: a spec that only waits for its review is not
// offered for implementation, and one with a deferred requirement is not
// offered for review.
func TestNextWorkQueuesFollowTheTrace(t *testing.T) {
	s, _ := startFixture(t, true, tracedWorkBody)
	if got, err := WorkFor(s).NextWork("implementation"); err != nil || got.Scope != "spec:dep" {
		t.Fatal("a spec waiting for review was offered for implementation", got, err)
	}
	if got, err := WorkFor(s).NextWork("review"); err != nil || got.Scope != "spec:work" {
		t.Fatal(got, err)
	}
	deferred := strings.Replace(strings.Replace(tracedWorkBody, "- [ ]", "- [x]", 1), "- R2 [satisfied]", "- R2 [deferred-integration: native run missing]", 1)
	s, _ = startFixture(t, true, deferred)
	got, err := WorkFor(s).NextWork("implementation")
	if err != nil || got.Scope != "spec:work" || got.Action != "implement" || !reflect.DeepEqual(got.Open, []string{"R2"}) {
		t.Fatal(got, err)
	}
	if got, err := WorkFor(s).NextWork("review"); err != nil || got.Action != "none" {
		t.Fatal("an unfinished spec was offered for review", got, err)
	}
}

// An unfinished spec never holds back the group of those that are ready.
func TestNextWorkAccumulatesWhatIsReady(t *testing.T) {
	s, _ := startFixture(t, true, tracedWorkBody)
	writeSettingsFile(t, s.Root, `{"schema_version":1,"values":{"gates.mode":"deferred","review.deferred_mode":"batch","review.batch_grouping":"accumulation"}}`)
	got, err := WorkFor(s).NextWork("review")
	if err != nil || !reflect.DeepEqual(got.Group, []string{"work"}) {
		t.Fatal(got, err)
	}
	reported := tracedWorkBody + "\n## 7. Final Report\n\nDone.\n"
	writeReviewFixture(t, s.Root, ".pose/specs/2026-09-27-work.md", reported)
	got, err = WorkFor(s).NextWork("spec:work")
	if err != nil || got.Action != "await-batch" || !reflect.DeepEqual(got.Limits[:1], []string{"open-tasks"}) {
		t.Fatal(got, err)
	}
	writeSettingsFile(t, s.Root, `{"schema_version":1,"values":{}}`)
	if got, err = WorkFor(s).NextWork("spec:work"); err != nil || got.Action == "await-batch" {
		t.Fatal("immediate gates waited for a batch", got, err)
	}
}

func TestNextWorkReviewSteps(t *testing.T) {
	run := func(status string) *ReviewRun { return &ReviewRun{RunID: "run-1", Status: status} }
	stopped := run(ReviewRunInterrupted)
	stopped.Interruption = &ReviewInterruption{Cause: "usage-limit", Resumable: true}
	ready := ReviewEvaluation{Required: true, BundleState: "ready-for-review", BundleID: "rvb-1"}
	for _, tc := range []struct {
		name    string
		review  ReviewEvaluation
		facts   reviewRunFacts
		action  string
		command string
	}{
		{"no evidence", ReviewEvaluation{Required: true, BundleState: "superseded", Blockers: []string{supersededInputsBlocker, noValidationEvidenceBlocker}}, reviewRunFacts{}, "validate", "pose validate --strict --report"},
		{"held", ReviewEvaluation{Required: true, BundleState: "needs-validation", Blockers: []string{"no change set"}}, reviewRunFacts{}, "resolve-blockers", "pose review bundle spec:x --json"},
		{"moved", ReviewEvaluation{Required: true, BundleState: "superseded", Blockers: []string{supersededInputsBlocker}}, reviewRunFacts{}, "seal", "pose review bundle spec:x --seal"},
		{"to seal", ReviewEvaluation{Required: true, BundleState: "ready-to-seal"}, reviewRunFacts{}, "seal", "pose review bundle spec:x --seal"},
		{"to dispatch", ready, reviewRunFacts{Delegated: true}, "dispatch", "pose delegate review spec:x"},
		{"person", ready, reviewRunFacts{}, "review", "pose review brief spec:x"},
		{"running", ready, reviewRunFacts{Active: &DelegationActiveRun{AttemptID: "rat-1"}, Latest: run(ReviewRunFailed)}, "wait-run", "pose delegate wait rat-1"},
		{"dead", ready, reviewRunFacts{Active: &DelegationActiveRun{AttemptID: "rat-1", Liveness: LockOwnerDead}}, "recover-run", "pose delegate ls --active"},
		{"completed", ready, reviewRunFacts{Latest: run(ReviewRunCompleted)}, "conclude-run", "pose review conclude run-1 --apply"},
		{"refused", ready, reviewRunFacts{Latest: run(ReviewRunCompleted), Conclusion: &ReviewConclusion{State: ReviewConclusionRefused, Reasons: []string{"why"}}}, "resolve-conclusion", "pose review conclude run-1"},
		{"interrupted", ready, reviewRunFacts{Latest: stopped}, "resume-run", "pose delegate resume run-1"},
		{"failed", ready, reviewRunFacts{Delegated: true, Latest: run(ReviewRunFailed)}, "dispatch", "pose delegate review spec:x --reason <why>"},
		{"negative", ReviewEvaluation{Required: true, BundleState: "changes-requested"}, reviewRunFacts{}, "fix-findings", "pose review-check spec:x --json"},
		{"approved", ReviewEvaluation{Required: true, Approved: true, BundleState: "ready-to-close"}, reviewRunFacts{}, "close", "pose close spec:x"},
		{"legacy", ReviewEvaluation{Required: true, Blockers: []string{"no review attempt exists for spec:x"}}, reviewRunFacts{}, "record-review", "pose review-check spec:x --json"},
	} {
		got, err := reviewStep(NextWork{}, CloseoutState{Scope: "spec:x", Review: tc.review, NextStep: &Diagnostic{Code: "record-fresh-review"}}, func() (reviewRunFacts, error) { return tc.facts, nil })
		if err != nil || got.Action != tc.action || got.Command != tc.command {
			t.Errorf("%s: %+v %v", tc.name, got, err)
		}
	}
	for code, want := range map[string]string{"answer-action-request": "pose action show ref", "continue-child": "pose next review:ref", "none": ""} {
		got, err := reviewStep(NextWork{}, CloseoutState{NextStep: &Diagnostic{Code: code, Refs: []string{"ref"}}}, nil)
		if err != nil || got.Command != want || (code == "none") != (got.Action == "terminal") {
			t.Errorf("%s: %+v %v", code, got, err)
		}
	}
}

// One review walks from missing evidence to its closeout over real records.
func TestNextWorkReviewLifecycle(t *testing.T) {
	root, s := reviewBundleFixture(t)
	policyPath := filepath.Join(root, ".pose/policy/review.json")
	policy, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewFixture(t, root, ".pose/policy/review.json", strings.Replace(string(policy), `"component_aware": true,`, `"component_aware": true, "review_bundles": true, "review_bundles_adopted_at": "2026-08-13",`, 1))
	graphPath := filepath.Join(root, ".pose/indexes/delivery-integrity.json")
	graph, err := os.ReadFile(graphPath)
	if err != nil {
		t.Fatal(err)
	}
	var bare DeliveryIntegrityGraph
	if err := json.Unmarshal(graph, &bare); err != nil {
		t.Fatal(err)
	}
	bare.ValidationResults = nil
	raw, _ := json.Marshal(bare)
	expect := func(want string) NextWork {
		t.Helper()
		got, err := WorkFor(s).NextWork("review:spec:backend")
		if err != nil || got.Action != want {
			t.Fatalf("want %s: %+v %v", want, got, err)
		}
		return got
	}
	federatedTestGit(t, root, "init", "-q")
	federatedTestGit(t, root, "add", "-A")
	federatedTestGit(t, root, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "subject")
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(raw))
	bindCurrentReviewFixture(t, s)
	expect("validate")
	writeReviewFixture(t, root, ".pose/indexes/delivery-integrity.json", string(graph))
	bindCurrentReviewFixture(t, s)
	expect("seal")
	now := time.Date(2026, 8, 13, 12, 0, 0, 0, time.UTC)
	bundle, err := Sealer(s).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	expect("review")
	negative := approvedBundleAttestation(bundle, "agent:test-review")
	negative.Decision = "changes-requested"
	negative.Findings = []ReviewFinding{{ID: "F1", Severity: "high", Disposition: "open", Action: "fix it"}}
	if _, err := Attestations(s).RecordReviewAttestation(negative, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	expect("fix-findings")
	if _, err := Attestations(s).RecordReviewAttestation(approvedBundleAttestation(bundle, "agent:test-review"), now.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	bindCurrentReviewFixture(t, s)
	expect("close")
}

func linkedWorktree(t *testing.T, root, branch string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "linked")
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "-b", branch, dir).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return dir
}

// A reservation made in one worktree holds in the others, for the queue and
// for the dispatch it is later bound to, and outlives the disposable cache.
func TestNextWorkReservationsCrossWorktrees(t *testing.T) {
	s, _ := startFixture(t, true, tracedWorkBody)
	other := ProjectRead{Root: linkedWorktree(t, s.Root, "elsewhere")}
	item, err := WorkFor(s).NextWork("review")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ClaimNextWork(s, item, "first"); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(InstancePath(s.Root, "cache")); err != nil {
		t.Fatal(err)
	}
	if _, err := ClaimNextWork(other, item, "second"); err == nil {
		t.Fatal("two worktrees claimed one review")
	}
	if got, err := WorkFor(other).NextWork("review"); err != nil || got.Action != "none" {
		t.Fatal(got, err)
	}
}

// Past the reservation, the branch of a spec's own worktree says it is taken.
func TestNextWorkSkipsASpecOfAnotherWorktree(t *testing.T) {
	s, _ := startFixture(t, true, strings.Replace(startSpecBody, "status: draft", "status: draft\npriority: 1", 1))
	own := ProjectRead{Root: linkedWorktree(t, s.Root, "spec/work")}
	if got, err := WorkFor(s).NextWork("implementation"); err != nil || got.Scope != "spec:dep" {
		t.Fatal(got, err)
	}
	if got, err := WorkFor(own).NextWork("implementation"); err != nil || got.Scope != "spec:work" {
		t.Fatal("the worktree of the spec lost it", got, err)
	}
	if err := os.RemoveAll(own.Root); err != nil {
		t.Fatal(err)
	}
	if got, err := WorkFor(s).NextWork("implementation"); err != nil || got.Scope != "spec:work" {
		t.Fatal("a worktree that is gone still holds its spec", got, err)
	}
}

// Two projects of one repository keep separate ledgers.
func TestNextWorkLedgerPerProject(t *testing.T) {
	s, _ := startFixture(t, true, tracedWorkBody)
	nested := filepath.Join(s.Root, "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	a, name, err := openQueueDir(s.Root, true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, inner, err := openQueueDir(nested, true)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if name == inner || a.Name() != b.Name() {
		t.Fatal(a.Name(), name, b.Name(), inner)
	}
}

// Separate processes, one per worktree, race for one item.
func TestQueueClaimProcess(t *testing.T) {
	if root := os.Getenv("POSE_TEST_QUEUE_CLAIM"); root != "" {
		s := ProjectRead{Root: root}
		item, err := WorkFor(s).NextWork("review")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := ClaimNextWork(s, item, "agent"); err == nil && got.Claimed {
			os.Exit(7)
		}
		return
	}
	s, _ := startFixture(t, true, tracedWorkBody)
	roots := []string{s.Root, linkedWorktree(t, s.Root, "one"), linkedWorktree(t, s.Root, "two")}
	var children []*exec.Cmd
	for i := range 6 {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestQueueClaimProcess$")
		cmd.Env = append(os.Environ(), "POSE_TEST_QUEUE_CLAIM="+roots[i%len(roots)], "TMPDIR="+t.TempDir())
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		children = append(children, cmd)
	}
	won := 0
	for _, cmd := range children {
		_ = cmd.Wait()
		switch cmd.ProcessState.ExitCode() {
		case 7:
			won++
		case 0:
		default:
			t.Error("child ended ", cmd.ProcessState)
		}
	}
	if won != 1 {
		t.Fatalf("%d processes claimed the same review", won)
	}
}

// A review running in another worktree outlives its ten-minute reservation;
// the queue still leaves it alone until the run ends.
func TestNextWorkSeesAReviewRunningInAnotherWorktree(t *testing.T) {
	s, _ := startFixture(t, true, tracedWorkBody)
	other := linkedWorktree(t, s.Root, "elsewhere")
	stop, _, err := markDelegationActive(other, ReviewRun{RunID: "run-1", AttemptID: "rat-1", Scope: "spec:work", Kind: ReviewBriefKindReview, Purpose: ReviewBriefKindReview, StartedAt: time.Now().UTC().Format(time.RFC3339Nano)}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	got, err := WorkFor(s).NextWork("review")
	stop()
	if err != nil || got.Action != "none" {
		t.Fatal("offered a review that is running elsewhere", got, err)
	}
	if got, err := WorkFor(s).NextWork("review"); err != nil || got.Scope != "spec:work" {
		t.Fatal("a run that ended still holds its review", got, err)
	}
}
