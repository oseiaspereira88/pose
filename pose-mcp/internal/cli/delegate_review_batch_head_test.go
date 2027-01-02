package cli

import (
	"encoding/json"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-batch-review-checks-out-the-batch-head R1, R2, D1: with
// --batch-head a run checks out at the batch head, past its own change-set
// head and through another spec's commit; the run records the basis and that
// commit, the brief lists it, and the run's checkout stands for its bundle.
func TestDelegateReviewChecksOutTheBatchHead(t *testing.T) {
	t.Parallel()
	root := groupInstance(t)
	agent := strings.Replace(roundsAgent("rounder", "other", false), `in=$(cat); echo \"session: rounds-sess-01\";`, `in=$(cat); echo \"session: rounds-sess-01\"; printf '%s' \"$in\" | grep -q '## Batch head checkout' && echo BATCH-SECTION;`, -1)
	if !strings.Contains(agent, "BATCH-SECTION") {
		t.Fatal("the batch agent was not built")
	}
	writeDelegation(t, root, delegationPolicy(agent))
	head := groupGit(t, root, "rev-parse", "HEAD")
	bundle, err := posemodel.Bundles(posemodel.Store{Root: root}).CurrentReviewBundle("spec:alpha")
	if err != nil || bundle == nil || bundle.CheckoutCommit() == head {
		t.Fatalf("alpha's bundle must check out before the batch head: %v %+v", err, bundle)
	}

	code, out, errOut := runPoseSplit(t, root, "delegate", "review", "spec:alpha", "--agent", "rounder", "--batch-head", "--json", "--reason", "batch review")
	var doc map[string]any
	if json.Unmarshal([]byte(out), &doc) != nil || doc["status"] != "completed" {
		t.Fatalf("batch-head run: %d %s %s", code, out, errOut)
	}
	run := runRecord(t, root, doc["run"].(string))
	if run.CheckoutBasis != posemodel.CheckoutBasisBatchHead || run.SealedCommit != head {
		t.Fatalf("the run did not check out at the batch head: basis=%q commit=%q head=%q", run.CheckoutBasis, run.SealedCommit, head)
	}
	if len(run.BatchCommits) != 1 || run.BatchCommits[0].Commit != head || strings.Join(run.BatchCommits[0].Specs, ",") != "beta" {
		t.Fatalf("the other spec's commit is not recorded: %+v", run.BatchCommits)
	}
	if !strings.Contains(run.Output, "BATCH-SECTION") {
		t.Fatalf("the brief did not carry the batch head section: %q", run.Output)
	}
	if why := posemodel.ReviewRuns(posemodel.Store{Root: root}).ReviewRunRecordStands(run); why != "" {
		t.Fatalf("a batch-head run does not stand for its bundle: %s", why)
	}

	// Without the flag the run checks out at the bundle's own commit.
	plain := ordinaryRun(t, root, "spec:alpha")
	if plain.CheckoutBasis != "" || plain.SealedCommit != bundle.CheckoutCommit() || len(plain.BatchCommits) != 0 {
		t.Fatalf("a run without --batch-head moved its checkout: %+v", plain)
	}

	// --batch-head is a review flag.
	if code, out, errOut := runPoseSplit(t, root, "delegate", "task", "-", "--batch-head"); code == 0 || !strings.Contains(out+errOut, "--batch-head") {
		t.Fatalf("a task accepted --batch-head: %d %s %s", code, out, errOut)
	}
}

// A batch head that does not descend from the bundle's checkout is refused
// before any run starts.
func TestDelegateReviewRefusesABatchHeadOffTheBranch(t *testing.T) {
	t.Parallel()
	root := groupInstance(t)
	writeDelegation(t, root, delegationPolicy(roundsAgent("rounder", "other", false)))
	bundle, _ := posemodel.Bundles(posemodel.Store{Root: root}).CurrentReviewBundle("spec:beta")
	// HEAD moves to a sibling of the bundle's checkout; the tree stays.
	groupGit(t, root, "reset", "-q", "--soft", bundle.CheckoutCommit()+"^")
	groupGit(t, root, "commit", "-q", "--allow-empty", "-m", "elsewhere")
	code, out, errOut := runPoseSplit(t, root, "delegate", "review", "spec:beta", "--agent", "rounder", "--batch-head", "--json", "--reason", "batch review")
	if code == 0 || !strings.Contains(out+errOut, "does not descend") {
		t.Fatalf("a batch head off the branch was used: %d %s %s", code, out, errOut)
	}
}

func batchRun(t *testing.T, root, scope string) (posemodel.ReviewRun, int, string) {
	t.Helper()
	code, out, errOut := runPoseSplit(t, root, "delegate", "review", scope, "--agent", "rounder", "--batch-head", "--json", "--reason", "batch review")
	var doc map[string]any
	if json.Unmarshal([]byte(out), &doc) != nil || doc["status"] != "completed" {
		return posemodel.ReviewRun{}, code, out + errOut
	}
	return runRecord(t, root, doc["run"].(string)), code, out
}

// Review round 1, F1: a subject entry another spec changed after alpha's
// change set does not stop the batch run. Sealed at the batch head, as a batch
// seals, the bundle holds the content the checkout shows; the older bundle,
// named by id, holds the change set's content, and the run names the entry
// whose checkout content differs from it.
func TestBatchHeadRunsPastLaterSubjectEdits(t *testing.T) {
	t.Parallel()
	root := groupInstance(t)
	writeDelegation(t, root, delegationPolicy(roundsAgent("rounder", "other", false)))
	older, _ := posemodel.Bundles(posemodel.Store{Root: root}).CurrentReviewBundle("spec:alpha")
	writeCloseoutCLIFile(t, root, "pose-mcp/lib.go", "package posemcp\n\n// edited by beta\n")
	groupGit(t, root, "add", "pose-mcp/lib.go")
	groupGit(t, root, "commit", "-q", "-m", "beta touches alpha's file", "-m", "POSE-Spec: beta")
	head := groupGit(t, root, "rev-parse", "HEAD")

	// The older bundle, by id: the entry is named as changed later.
	code, out, errOut := runPoseSplit(t, root, "delegate", "review", older.BundleID, "--agent", "rounder", "--batch-head", "--json", "--reason", "batch review")
	var doc map[string]any
	if json.Unmarshal([]byte(out), &doc) == nil && doc["status"] == "completed" {
		run := runRecord(t, root, doc["run"].(string))
		if strings.Join(run.BatchTouched, ",") != "pose-mcp/lib.go" || run.SealedCommit != head {
			t.Fatalf("the changed entry is not named: %+v", run)
		}
	} else if !strings.Contains(out+errOut, "superseded by current semantic inputs") {
		t.Fatalf("the older bundle neither ran nor was refused as stale: %d %s %s", code, out, errOut)
	}

	// Sealed again at the batch head, as the batch does: the run goes on.
	sealBetaOnHead(t, root)
	run, code, out := batchRun(t, root, "spec:alpha")
	if run.RunID == "" || run.SealedCommit != head || len(run.BatchCommits) != 2 || run.BatchCommits[1].Commit != head {
		t.Fatalf("the batch run stopped: %d %s %+v", code, out, run)
	}
}

// Review round 1, F11: a batch run at the bundle's own commit is recorded as
// part of the batch, with nothing in between.
func TestBatchHeadAtTheBundlesOwnCommitIsRecorded(t *testing.T) {
	t.Parallel()
	root := groupInstance(t)
	writeDelegation(t, root, delegationPolicy(roundsAgent("rounder", "other", false)))
	run, code, out := batchRun(t, root, "spec:beta")
	if run.RunID == "" || run.CheckoutBasis != posemodel.CheckoutBasisBatchHead || len(run.BatchCommits) != 0 {
		t.Fatalf("a batch run at its own commit: %d %s %+v", code, out, run)
	}
}

// Review round 1, F2: a group pins one batch head and checks every member
// before any starts.
func TestBatchHeadGroupChecksEveryMemberFirst(t *testing.T) {
	t.Parallel()
	root := groupInstance(t)
	writeDelegation(t, root, delegationPolicy(roundsAgent("rounder", "other", false)))
	alpha, _ := posemodel.Bundles(posemodel.Store{Root: root}).CurrentReviewBundle("spec:alpha")
	// HEAD descends from alpha's bundle but not from beta's.
	groupGit(t, root, "reset", "-q", "--soft", alpha.CheckoutCommit())
	groupGit(t, root, "commit", "-q", "--allow-empty", "-m", "elsewhere")
	code, out, errOut := runPoseSplit(t, root, "delegate", "review", "--agent", "rounder", "--group", "b1", "--batch-head", "--reason", "batch", "--json", "spec:alpha", "spec:beta")
	if code == 0 || !strings.Contains(out+errOut, "spec:beta") || !strings.Contains(out+errOut, "does not descend") {
		t.Fatalf("the group did not refuse up front: %d %s %s", code, out, errOut)
	}
	// The JSON caller gets the group's document: the failing member with
	// its error, every member not started (batch review round 9).
	var doc struct {
		Schema  string           `json:"schema"`
		Members []map[string]any `json:"members"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || doc.Schema != "pose.delegate.group/v1" || len(doc.Members) != 2 || doc.Members[1]["error"] == nil || doc.Members[0]["status"] != "not-started" {
		t.Fatalf("the preflight failure is not a group document: %v %s", err, out)
	}
	// Text names each member not started too (batch round 26,
	// G43PreflightText).
	_, tout, terr := runPoseSplit(t, root, "delegate", "review", "--agent", "rounder", "--group", "b1", "--batch-head", "--reason", "batch", "spec:alpha", "spec:beta")
	for _, m := range []string{"spec:alpha did not start", "spec:beta did not start"} {
		if !strings.Contains(tout+terr, m) {
			t.Fatalf("the text preflight failure does not name %q: %s %s", m, tout, terr)
		}
	}
	runs, _ := posemodel.ReviewRuns(posemodel.Store{Root: root}).ListReviewRuns("")
	for _, r := range runs {
		if r.Group == "b1" {
			t.Fatalf("a member started before the group was checked: %+v", r)
		}
	}
}
