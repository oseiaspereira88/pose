package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 28, Round3StaleStatus: groups recorded as running by a pass
// that ended are not shown as running; while a batch command holds the
// lock they are.
func TestStatusDoesNotShowAnAbandonedPassAsRunning(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	b, err := loadOpenBatch(root)
	if err != nil || b == nil {
		t.Fatal(err)
	}
	b.Running = []string{b.Groups[0].Name}
	if err := saveBatch(root, b); err != nil {
		t.Fatal(err)
	}
	_, sout, _ := runPoseSplit(t, root, "review", "batch", "status")
	if !strings.Contains(sout, "review_batch.running=none: ") {
		t.Fatalf("Round3StaleStatus: an abandoned pass shown as running: %s", sout)
	}
	release, err := lockBatches(root)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	_, sout, _ = runPoseSplit(t, root, "review", "batch", "status")
	if !strings.Contains(sout, "review_batch.running="+b.Groups[0].Name) {
		t.Fatalf("a live pass is not shown as running: %s", sout)
	}
}

// Batch round 28, Round3ResetAdvice: the advice is the latest future reset
// of the limited members, the one the run waits for.
func TestTheResetAdviceIsTheLatestReset(t *testing.T) {
	t.Parallel()
	later := time.Now().Add(3 * time.Hour).UTC().Format(time.RFC3339Nano)
	sooner := time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)
	b := &reviewBatch{State: "open", Scopes: []reviewBatchScope{
		{Slug: "a", State: batchInterrupted, ResetAt: later},
		{Slug: "b", State: batchInterrupted, ResetAt: sooner},
	}}
	if got := batchNextAction(b); !strings.Contains(got, later) {
		t.Fatalf("Round3ResetAdvice: %s", got)
	}
}

// Batch round 28, Round3UnreadableResult: a missing or truncated group
// report is an unknown outcome; admission stays stopped while the ledger
// cannot rule out a usage limit, and a readable empty report is not
// unknown.
func TestAnUnreadableGroupReportStopsAdmission(t *testing.T) {
	t.Parallel()
	// A worktree whose ledger cannot be read: a file where the directory
	// would be.
	missing := filepath.Join(t.TempDir(), "worktree")
	if err := os.WriteFile(missing, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{"", `{"members":[{"scope":"spec:x"`} {
		limited, why := dispatchOutcomeReachedLimit(missing, out, []string{"x"}, time.Now())
		if !limited || why == nil {
			t.Fatalf("Round3UnreadableResult: %q admitted more work: %v %v", out, limited, why)
		}
	}
	if limited, why := dispatchOutcomeReachedLimit(missing, `{"members":[]}`, []string{"x"}, time.Now()); limited || why != nil {
		t.Fatalf("a readable empty report stopped admission: %v %v", limited, why)
	}
}

// Batch round 28, Round3Admission: a limit reached while an admission's
// record is saved withdraws that admission before its dispatch launches.
func TestALimitReachedDuringAdmissionWithdrawsIt(t *testing.T) {
	oldDispatch, oldHook := batchDispatchChild, batchAfterAdmissionSave
	t.Cleanup(func() { batchDispatchChild, batchAfterAdmissionSave = oldDispatch, oldHook })
	batchDispatchChild = func(_, _ string, args ...string) (int, string, string) {
		if args[3] == "g1" {
			return 0, `{"members":[{"scope":"spec:x","status":"not-started","reason":"the agent reached its usage limit on 2099-01-01T00:00:00Z"}]}`, ""
		}
		return 0, `{"members":[]}`, ""
	}
	admissions := 0
	batchAfterAdmissionSave = func() {
		admissions++
		if admissions == 2 {
			// g1 ends at its limit while g2's admission is being saved.
			time.Sleep(150 * time.Millisecond)
		}
	}
	root, b, jobs := scheduleBatch(t, "g1", "g2", "g3")
	limited, err := dispatchGroupsInParallel(root, root, b, jobs, 2, &hints{})
	if err != nil || !limited {
		t.Fatalf("the limit was not reported: %v %v", err, limited)
	}
	if jobs[1].started || jobs[2].started {
		t.Fatalf("Round3Admission: a group launched after a limit reached during its admission: %v %v", jobs[1].started, jobs[2].started)
	}
	if len(b.Running) != 0 {
		t.Fatalf("a withdrawn admission is still recorded as running: %v", b.Running)
	}
}

// Batch round 28, Round3RetryRecords: the run a member retried after a
// refused continuation is read from the group report and its records are
// bound to the member with the final run's.
func TestARetriedRunsRecordsAreTheMembers(t *testing.T) {
	t.Parallel()
	doc := parseGroupDispatch(`{"members":[{"scope":"spec:x","result":{"run":"rrn-final"},"retried_after":"rrn-refused"}]}`)
	if len(doc.Members) != 1 || doc.Members[0].RetriedAfter != "rrn-refused" {
		t.Fatalf("Round3RetryRecords: the retried run is not read: %+v", doc.Members)
	}
	dir := t.TempDir()
	records := []string{".pose/reviews/runs/rrn-final.json", ".pose/reviews/runs/rrn-refused.json", ".pose/reviews/runs/rrn-other.json"}
	kept := recordsOfRuns(dir, records, []posemodel.ReviewRun{{RunID: "rrn-final"}, {RunID: "rrn-refused"}})
	if strings.Join(kept, ",") != ".pose/reviews/runs/rrn-final.json,.pose/reviews/runs/rrn-refused.json" {
		t.Fatalf("Round3RetryRecords: the member's records are %v", kept)
	}
}
