package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Spec pose-run-verification-pins-brief-inputs.

// moveRunRecords moves every file under .pose whose name carries id from
// root to dir, or back when back is set.
func moveRunRecords(t *testing.T, root, dir, id string, back bool) {
	t.Helper()
	from, to := filepath.Join(root, ".pose"), dir
	if back {
		from, to = dir, filepath.Join(root, ".pose")
	}
	var moved int
	err := filepath.Walk(from, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.Contains(filepath.Base(path), id) {
			return err
		}
		rel, _ := filepath.Rel(from, path)
		target := filepath.Join(to, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		moved++
		return os.Rename(path, target)
	})
	if err != nil || moved == 0 {
		t.Fatalf("moving the records of %s: %d moved, %v", id, moved, err)
	}
}

// R3, R4: the runs of an earlier bundle, kept apart while the next bundle
// was reviewed and approved and brought back afterwards, leave the approval
// standing. Before, they changed the round the verifier derived, so the
// re-rendered brief gained a previous-round section the run was never sent.
func TestRetainingAnEarlierBundlesRunsKeepsTheApproval(t *testing.T) {
	f, _, _ := approvedOverKeptRuns(t, false)
	if v, err := f.store.VerifyReviewBundle(f.bundle.Payload.Scope.Ref); err != nil || !v.Approved {
		t.Fatalf("retaining an earlier bundle's runs broke the approval: %+v %v", v.Blockers, err)
	}
}

// D1: a finding the retained runs report is still open, and an approval that
// never accounted for it is refused, as before.
func TestARetainedFindingTheRunWasNotBriefedWithStaysOpen(t *testing.T) {
	f, _, _ := approvedOverKeptRuns(t, true)
	v, err := f.store.VerifyReviewBundle(f.bundle.Payload.Scope.Ref)
	if err != nil || v.Approved || !strings.Contains(strings.Join(v.Blockers, " "), "recorded after it was briefed: R1-N1") {
		t.Fatalf("an unaccounted retained finding was approved over: approved=%v %+v %v", v.Approved, v.Blockers, err)
	}
}

// approvedOverKeptRuns approves the scope's next bundle while the earlier
// bundle's runs are kept apart, then brings them back. With finding, one of
// them requests changes with a finding.
func approvedOverKeptRuns(t *testing.T, finding bool) (runProvenanceFixture, string, string) {
	t.Helper()
	f, draftPath := conclusionFixture(t)
	earlier := []string{f.run.RunID}
	if finding {
		draft := draftFrom(t, approvedBundleAttestation(f.bundle, "agent:reviewer"), []ReviewDraftFinding{{ID: "N1", Severity: "medium", Disposition: "blocker", File: "api/server.go", Line: 1, Summary: "a finding"}})
		draft = strings.Replace(strings.Replace(draft, `"decision":"approved"`, `"decision":"changes-requested"`, 1), "decision: approved", "decision: changes-requested", 1)
		if err := os.WriteFile(draftPath, []byte(draft), 0o600); err != nil {
			t.Fatal(err)
		}
		earlier = append(earlier, dispatchConclusion(t, f, "a finding").RunID)
	}
	kept := t.TempDir()
	for _, id := range earlier {
		moveRunRecords(t, f.store.Root, kept, id, false)
	}

	// Seals have second precision: the next bundle is sealed after the
	// earlier run ended, so that run precedes it in the round chain.
	time.Sleep(1100 * time.Millisecond)
	writeReviewFixture(t, f.store.Root, "api/server.go", "package api\n\nfunc Ready() bool { return false }\n")
	f.bundle = resealAfter(t, f)
	if err := os.WriteFile(draftPath, []byte(draftFrom(t, approvedBundleAttestation(f.bundle, "agent:reviewer"), nil)), 0o600); err != nil {
		t.Fatal(err)
	}
	run := dispatchConclusion(t, f, "the next bundle")
	if run.Round != 1 {
		t.Fatalf("the next bundle's run is round %d, want 1 while the earlier run is kept apart", run.Round)
	}
	if conclusion, err := f.store.ConcludeReviewRun(run.RunID, f.key.Name, true, time.Now()); err != nil || conclusion.State != ReviewConclusionRecorded || conclusion.Attestation == "" {
		t.Fatalf("conclusion: %+v %v", conclusion, err)
	}
	if v, err := f.store.VerifyReviewBundle(f.bundle.Payload.Scope.Ref); err != nil || !v.Approved {
		t.Fatalf("the approval does not verify before the earlier runs are retained: %+v %v", v.Blockers, err)
	}

	for _, id := range earlier {
		moveRunRecords(t, f.store.Root, kept, id, true)
	}
	if round, err := f.store.ReviewRoundOf(f.bundle); err != nil || round.Number != 2 {
		t.Fatalf("the retained runs do not move the derived round: %+v %v", round.Number, err)
	}
	return f, draftPath, kept
}
