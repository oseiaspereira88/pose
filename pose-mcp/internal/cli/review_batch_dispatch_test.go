package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// dispatchingInstance is the batch fixture under a flow policy, with a file
// that holds one line for each time the reviewer was called.
func dispatchingInstance(t *testing.T, policy, limitFile string) (string, func() int) {
	t.Helper()
	root := batchInstance(t, limitFile)
	calls := filepath.Join(t.TempDir(), "calls")
	path := filepath.Join(root, ".pose/policy/delegation.json")
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), "in=$(cat);") {
		t.Fatalf("the fixture reviewer changed: %v", err)
	}
	writeCloseoutCLIFile(t, root, ".pose/policy/delegation.json", strings.ReplaceAll(string(raw), "in=$(cat);", "in=$(cat); echo called >> '"+calls+"';"))
	writeCloseoutCLIFile(t, root, ".pose/policy/settings.json", `{"schema_version":1,"values":{"flow.policy":"`+policy+`"}}`)
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "flow policy", "-m", "POSE-Spec: batchspec")
	return root, func() int {
		raw, _ := os.ReadFile(calls)
		return strings.Count(string(raw), "called")
	}
}

func dispatch(t *testing.T, root string, args ...string) (int, dispatchReport) {
	t.Helper()
	code, out, errOut := runPoseSplit(t, root, append([]string{"review", "batch", "dispatch", "--json"}, args...)...)
	var r dispatchReport
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("%v: %v\n%s\n%s", args, err, out, errOut)
	}
	return code, r
}

var dispatchApply = []string{"--apply", "--trailer", "batchspec", "--lead", "openai/implementation-model", "--agent", "approver"}

func moveOrigin(t *testing.T, root string) string {
	t.Helper()
	writeCloseoutCLIFile(t, root, "pose-mcp/other.go", "package posemcp\n\nconst other = 1\n")
	groupGit(t, root, "add", "-A")
	groupGit(t, root, "commit", "-q", "-m", "other work", "-m", "POSE-Spec: other")
	return groupGit(t, root, "rev-parse", "HEAD")
}

func TestDispatchPreviewChangesNothing(t *testing.T) {
	t.Parallel()
	root, calls := dispatchingInstance(t, "batched", "")
	head := groupGit(t, root, "rev-parse", "HEAD")
	code, r := dispatch(t, root)
	if code != 0 || r.Action != dispatchPrepare || r.Applied || r.Trigger == nil || !strings.Contains(strings.Join(r.Trigger.Triggers, ","), posemodel.DispatchByAge) || !strings.Contains(r.NextAction, "--apply") {
		t.Fatalf("%d %+v", code, r)
	}
	// Opening a batch needs its trailer and lead, asked before any change.
	if code, r := dispatch(t, root, "--apply"); code != 1 || r.Applied || !strings.Contains(r.Error, "--trailer and --lead") {
		t.Fatalf("%d %+v", code, r)
	}
	if b, err := loadOpenBatch(root); err != nil || b != nil || calls() != 0 || groupGit(t, root, "rev-parse", "HEAD") != head || groupGit(t, root, "status", "--porcelain") != "" {
		t.Fatalf("a preview changed the project: %+v %v, %d call(s)", b, err, calls())
	}
	// Sequential flow never dispatches a batch, whatever is asked.
	writeCloseoutCLIFile(t, root, ".pose/policy/settings.json", `{"schema_version":1,"values":{"flow.policy":"sequential"}}`)
	if code, r := dispatch(t, root, dispatchApply...); code != 0 || r.Action != dispatchWait || r.Applied || calls() != 0 {
		t.Fatalf("%d %+v", code, r)
	}
}

func TestDispatchRevalidatesAMovedBase(t *testing.T) {
	t.Parallel()
	root, calls := dispatchingInstance(t, "batched", "")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatal(out)
	}
	stale, err := loadOpenBatch(root)
	if err != nil {
		t.Fatal(err)
	}
	if code, r := dispatch(t, root); code != 0 || r.Action != dispatchRun {
		t.Fatalf("an open batch on its own base is not continued: %d %+v", code, r)
	}
	base := moveOrigin(t, root)
	code, r := dispatch(t, root)
	if code != 0 || r.Action != dispatchRevalidate || r.BatchBase != stale.BaseCommit || r.CurrentBase != base {
		t.Fatalf("%d %+v", code, r)
	}
	// The same batch, once something of it began, dispatches nothing else on
	// evidence of the old base, and is not thrown away.
	begun := *stale
	begun.Running = []string{"settled-group"}
	if err := saveBatch(root, &begun); err != nil {
		t.Fatal(err)
	}
	code, r = dispatch(t, root, dispatchApply...)
	if code != 0 || r.Action != dispatchSettle || calls() != 0 || r.Batch.ID != stale.ID || r.Batch.scope("beta").State != batchSealed || !strings.Contains(r.NextAction, "finish --abandon") {
		t.Fatalf("%d %d call(s) %+v", code, calls(), r)
	}
	if err := saveBatch(root, stale); err != nil {
		t.Fatal(err)
	}
	// Untouched, it is replaced: one validation and one review on the new base.
	code, r = dispatch(t, root, "--apply", "--agent", "approver")
	if code != 0 || !r.Applied || r.Batch.ID == stale.ID || r.Batch.BaseCommit != base || r.Batch.Trailer != "batchspec" || r.Batch.scope("beta").State != batchClosed || calls() != 1 {
		t.Fatalf("%d %d call(s) %+v", code, calls(), r)
	}
	if _, err := os.Stat(stale.Worktree); !os.IsNotExist(err) || strings.Contains(groupGit(t, root, "branch", "--list"), stale.Branch) {
		t.Fatal("the stale batch left its worktree or branch")
	}
	if groupGit(t, root, "rev-parse", "HEAD") != base {
		t.Fatal("the stale batch reached the origin")
	}
}

// An edit in the batch worktree is a person's: the batch is not discarded.
func TestDispatchKeepsAnEditedBatch(t *testing.T) {
	t.Parallel()
	root, _ := dispatchingInstance(t, "batched", "")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatal(out)
	}
	b, err := loadOpenBatch(root)
	if err != nil {
		t.Fatal(err)
	}
	moveOrigin(t, root)
	writeCloseoutCLIFile(t, b.Worktree, "pose-mcp/beta.go", "package posemcp\n\nconst fixed = 1\n")
	if code, r := dispatch(t, root); code != 0 || r.Action != dispatchSettle {
		t.Fatalf("%d %+v", code, r)
	}
}

func TestDispatchResumesWithoutANewAttempt(t *testing.T) {
	t.Parallel()
	limit := filepath.Join(t.TempDir(), "limited")
	if err := os.WriteFile(limit, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	root, calls := dispatchingInstance(t, "continuous", limit)
	// A preparation that stopped is taken up again.
	dead := &reviewBatch{Schema: reviewBatchSchema, ID: "20260101T000000-dead", State: batchPreparing, Branch: "pose-batch/dead", Worktree: filepath.Join(t.TempDir(), "gone"), Origin: groupGit(t, root, "symbolic-ref", "--short", "HEAD"), Trailer: "batchspec", Lead: "openai/implementation-model"}
	if err := saveBatch(root, dead); err != nil {
		t.Fatal(err)
	}
	code, r := dispatch(t, root, "--apply", "--agent", "approver")
	if code != 0 || r.Action != dispatchRevalidate || r.Batch.scope("beta").State != batchInterrupted || calls() != 1 {
		t.Fatalf("%d %d call(s) %+v", code, calls(), r)
	}
	batch, first := r.Batch.ID, r.Batch.scope("beta").Run
	// The reset is still ahead: another call waits for it.
	if code, r := dispatch(t, root, dispatchApply...); code != 0 || r.Batch.ID != batch || calls() != 1 || !strings.Contains(r.NextAction, "limited until") {
		t.Fatalf("%d %d call(s) %+v", code, calls(), r)
	}
	if err := os.Remove(limit); err != nil {
		t.Fatal(err)
	}
	code, r = dispatch(t, root, append([]string{"--now"}, dispatchApply...)...)
	if code != 0 || r.Action != dispatchRun || r.Batch.ID != batch || r.Batch.scope("beta").State != batchClosed || calls() != 2 {
		t.Fatalf("%d %d call(s) %+v", code, calls(), r)
	}
	runs, err := posemodel.ReviewRuns(posemodel.Store{Root: r.Batch.Worktree}).ListReviewRuns("")
	if err != nil || continuationOf(runs, first) == nil {
		t.Fatalf("the interrupted run was not continued: %v %+v", err, runs)
	}
	// A reviewed batch is left to a person, and dispatches nothing more.
	if code, r := dispatch(t, root, dispatchApply...); code != 0 || r.Action != dispatchHandoff || r.Applied || !strings.Contains(r.NextAction, "finish") || calls() != 2 {
		t.Fatalf("%d %d call(s) %+v", code, calls(), r)
	}
	if code, _, out := runBatch(t, root, "finish"); code != 0 {
		t.Fatal(out)
	}
	if code, r := dispatch(t, root, dispatchApply...); code != 0 || r.Trigger == nil || strings.Contains(strings.Join(r.Trigger.Ready, ","), "beta") || calls() != 2 {
		t.Fatalf("%d %d call(s) %+v", code, calls(), r)
	}
}

// A reviewed spec waits for its correction, not for another review of the same
// content.
func TestDispatchHoldsAReviewedSpec(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	groupGit(t, root, "init", "-q")
	commit := func(path, trailer string) string {
		writeCloseoutCLIFile(t, root, path, path+trailer+"\n")
		groupGit(t, root, "add", "-A")
		groupGit(t, root, "commit", "-q", "--allow-empty", "-m", "change", "-m", "POSE-Spec: "+trailer)
		return groupGit(t, root, "rev-parse", "HEAD")
	}
	sealed := commit("a.go", "a")
	run := posemodel.ReviewRun{RunID: "rvr-1", Scope: "spec:a", Kind: posemodel.ReviewBriefKindReview, Status: posemodel.ReviewRunCompleted, SealedCommit: sealed, EndedAt: "2026-12-10T00:00:00Z"}
	lost := []string(nil)
	hold := func(slugs ...string) map[string]string {
		t.Helper()
		held, _, err := dispatchHolds(root, "batchspec", slugs, func() ([]posemodel.ReviewRun, []string, error) { return []posemodel.ReviewRun{run}, lost, nil })
		if err != nil {
			t.Fatal(err)
		}
		return held
	}
	if held := hold("a", "b", "batchspec"); held["a"] == "" || held["b"] != "" || held["batchspec"] == "" {
		t.Fatal(held)
	}
	commit("b.go", "b")
	commit(".pose/indexes/spec-graph.json", "a")
	if held := hold("a"); held["a"] == "" {
		t.Fatal("another spec's commit and an index count as a correction")
	}
	writeCloseoutCLIFile(t, root, "a.go", "corrected\n")
	groupGit(t, root, "commit", "-qam", "fix", "-m", "POSE-Spec: a")
	if held := hold("a"); held["a"] != "" {
		t.Fatal(held)
	}
	// An earlier commit that Git lost proves nothing unchanged, and a failed
	// run reviewed nothing.
	run.SealedCommit = strings.Repeat("0", 40)
	if held := hold("a"); held["a"] != "" {
		t.Fatal(held)
	}
	run.SealedCommit, run.Status = groupGit(t, root, "rev-parse", "HEAD"), posemodel.ReviewRunFailed
	if held := hold("a"); held["a"] != "" {
		t.Fatal(held)
	}
	lost = []string{"rvr-2"}
	if _, _, err := dispatchHolds(root, "", []string{"a"}, func() ([]posemodel.ReviewRun, []string, error) { return nil, lost, nil }); err == nil {
		t.Fatal("a ledger read in part dispatches")
	}
}

// What the dispatch leaves out is not sealed either, and the batch says why.
func TestDispatchSealsOnlyWhatIsDue(t *testing.T) {
	t.Parallel()
	root, _ := dispatchingInstance(t, "batched", "")
	b, err := prepareReviewBatch(root, "batchspec", "openai/implementation-model", false, map[string]string{"beta": "nothing of it changed"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if s := b.scope("beta"); s.State != batchSkipped || !strings.Contains(s.Reason, "nothing of it changed") || batchPending(b) {
		t.Fatalf("%+v", b.Scopes)
	}
}

func TestDispatchOptions(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, args := range [][]string{{"dispatch", "--abandon"}, {"dispatch", "--parallel", "0"}, {"run", "--apply"}, {"dispatch", "--independence", "none"}, {"dispatch", "--trailer", "Not A Slug"}} {
		if code, _, _ := runPoseSplit(t, root, append([]string{"review", "batch"}, args...)...); code != 2 {
			t.Errorf("%v: %d", args, code)
		}
	}
}
