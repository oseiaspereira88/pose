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
	root := groupInstance(t)
	agent := strings.Replace(roundsAgent("rounder", "other", false), `in=$(cat); echo \"session: rounds-sess-01\";`, `in=$(cat); echo \"session: rounds-sess-01\"; printf '%s' \"$in\" | grep -q '## Batch head checkout' && echo BATCH-SECTION;`, -1)
	if !strings.Contains(agent, "BATCH-SECTION") {
		t.Fatal("the batch agent was not built")
	}
	writeDelegation(t, root, delegationPolicy(agent))
	head := groupGit(t, root, "rev-parse", "HEAD")
	bundle, err := posemodel.Store{Root: root}.CurrentReviewBundle("spec:alpha")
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
	if why := (posemodel.Store{Root: root}).ReviewRunRecordStands(run); why != "" {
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
	root := groupInstance(t)
	writeDelegation(t, root, delegationPolicy(roundsAgent("rounder", "other", false)))
	bundle, _ := posemodel.Store{Root: root}.CurrentReviewBundle("spec:beta")
	// HEAD moves to a sibling of the bundle's checkout; the tree stays.
	groupGit(t, root, "reset", "-q", "--soft", bundle.CheckoutCommit()+"^")
	groupGit(t, root, "commit", "-q", "--allow-empty", "-m", "elsewhere")
	code, out, errOut := runPoseSplit(t, root, "delegate", "review", "spec:beta", "--agent", "rounder", "--batch-head", "--json", "--reason", "batch review")
	if code == 0 || !strings.Contains(out+errOut, "does not descend") {
		t.Fatalf("a batch head off the branch was used: %d %s %s", code, out, errOut)
	}
}
