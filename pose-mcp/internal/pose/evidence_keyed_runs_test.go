package pose

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func withKeyedEvidence(t *testing.T) {
	t.Helper()
	writes, any := keyedEvidenceWrites, keyedEvidenceAnyLayout
	keyedEvidenceWrites, keyedEvidenceAnyLayout = true, true
	t.Cleanup(func() { keyedEvidenceWrites, keyedEvidenceAnyLayout = writes, any })
}

// Spec pose-evidence-ledgers-keyed-by-scope R1, R2: a delegated review kept
// with its bundle — run, transcript, witness, proof, conclusion and the
// run-backed attestation — is read by scope and by id, and approves.
func TestAKeyedReviewIsKeptAndReadWithItsBundle(t *testing.T) {
	withKeyedEvidence(t)
	f, draftPath := conclusionFixture(t)
	bundleDir := path.Join(".pose/evidence/spec/backend", f.bundle.BundleID)
	if f.bundle.Path != bundleDir+"/bundle.json" {
		t.Fatalf("bundle at %s", f.bundle.Path)
	}
	att := approvedBundleAttestation(f.bundle, "agent:reviewer")
	if err := os.WriteFile(draftPath, []byte(draftFrom(t, att, nil)), 0o600); err != nil {
		t.Fatal(err)
	}
	run := dispatchConclusion(t, f, "the typed conclusion")
	runDir := path.Join(bundleDir, "runs", run.RunID)
	if run.Path != runDir+"/record.json" || run.TranscriptPath != runDir+"/transcript" {
		t.Fatalf("run at %s, transcript %s", run.Path, run.TranscriptPath)
	}
	for _, rel := range []string{runDir + "/record.json", runDir + "/transcript", runDir + "/witness.json"} {
		if _, err := os.Stat(filepath.Join(f.store.Root, rel)); err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
	}
	conclusion, err := Conclusions(f.store).ConcludeReviewRun(run.RunID, f.key.Name, true, time.Now())
	if err != nil || conclusion.State != ReviewConclusionRecorded || conclusion.Attestation == "" || conclusion.ProofID == "" {
		t.Fatalf("conclusion: %+v %v", conclusion, err)
	}
	for _, rel := range []string{
		bundleDir + "/conclusions/" + run.RunID + ".json",
		runDir + "/proofs/" + conclusion.ProofID + ".json",
		bundleDir + "/attestations/" + conclusion.Attestation + ".json",
	} {
		if _, err := os.Stat(filepath.Join(f.store.Root, rel)); err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
	}
	for _, v1 := range []string{"review-bundles", "review-attestations", "review-runs", "review-run-ledger", "review-run-proofs", "review-conclusions"} {
		if _, err := os.Stat(filepath.Join(f.store.Root, ".pose", v1)); err == nil {
			t.Errorf("the ledger directory %s was written", v1)
		}
	}
	verification, err := Verification(f.store).VerifyReviewBundle(f.bundle.Payload.Scope.Ref)
	if err != nil || !verification.Approved {
		t.Fatalf("verify: %+v %v", verification.Blockers, err)
	}
	runs, lost, err := ReviewRuns(f.store).ReadReviewRunsOfScope("spec:backend")
	if err != nil || len(runs) != 2 || len(lost) != 0 {
		t.Fatalf("scope runs: %d %v %v", len(runs), lost, err)
	}
	if loaded, err := ReviewRuns(f.store).LoadProvenanceReviewRun(run.RunID); err != nil || loaded.RunID != run.RunID {
		t.Fatalf("by id: %v", err)
	}
	if recorded, err := Conclusions(f.store).ReadReviewConclusion(run.RunID); err != nil || recorded == nil || recorded.Attestation != conclusion.Attestation {
		t.Fatalf("conclusion by id: %+v %v", recorded, err)
	}
	if other, _, err := ReviewRuns(f.store).ReadReviewRunsOfScope("spec:other"); err != nil || len(other) != 0 {
		t.Fatalf("another scope: %d %v", len(other), err)
	}
}

// R3: a keyed run whose record was rewritten, or lost beside its witness, is
// a loss of its scope's history.
func TestAKeyedRunRewrittenOrLostIsALoss(t *testing.T) {
	withKeyedEvidence(t)
	f := provenanceRunFixture(t, "openai", "review-model")
	runDir := filepath.Join(f.store.Root, filepath.FromSlash(path.Dir(f.run.Path)))
	record := filepath.Join(runDir, "record.json")
	raw, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, []byte(strings.Replace(string(raw), "{", "{ ", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	_, lost, err := ReviewRuns(f.store).ReadReviewRunsOfScope("spec:backend")
	if err != nil || !strings.Contains(strings.Join(lost, ";"), "rewritten witnessed run "+f.run.RunID) {
		t.Fatalf("a rewritten record: %v %v", lost, err)
	}
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	_, lost, err = ReviewRuns(f.store).ReadReviewRunsOfScope("spec:backend")
	if err != nil || !strings.Contains(strings.Join(lost, ";"), "missing run record "+f.run.RunID) {
		t.Fatalf("a lost record: %v %v", lost, err)
	}
	if _, err := ReviewRuns(f.store).LoadProvenanceReviewRun(f.run.RunID); err == nil {
		t.Fatal("a lost run was loaded")
	}
}

// R5: the history check takes a move the relocation journal records for a
// move, and still finds an edit under the new spelling.
func TestTheRunHistoryTakesRecordedMovesAndFindsEditsAfterThem(t *testing.T) {
	f := provenanceRunFixture(t, "openai", "review-model")
	root := f.store.Root
	commit := func(msg string) {
		snapshotTestGit(t, root, "add", "-A")
		snapshotTestGit(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", msg)
	}
	commit("runs")
	plan, err := LayoutFor(f.store).PlanLayoutMigration()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LayoutFor(f.store).ApplyLayoutMigration(plan.Digest); err != nil {
		t.Fatal(err)
	}
	commit("layout 2")
	store := Store{Root: root}
	findings, err := ReviewRuns(store).ReviewRunHistoryFindings()
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range findings {
		if strings.Contains(finding, "immutable review evidence changed") {
			t.Fatalf("a recorded move was taken for a rewrite: %v", findings)
		}
	}
	transcript := filepath.Join(root, ".pose/evidence/review-runs", f.run.RunID+".transcript")
	if err := os.WriteFile(transcript, []byte("rewritten\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	commit("edit")
	findings, _ = ReviewRuns(store).ReviewRunHistoryFindings()
	if !strings.Contains(strings.Join(findings, "\n"), "M\t.pose/evidence/review-runs/"+f.run.RunID+".transcript") {
		t.Fatalf("an edit under the layout-2 spelling was not found: %v", findings)
	}
	// Once the destination is gone, the move no longer accounts for the
	// deletion of the layout-1 path.
	if err := os.Remove(transcript); err != nil {
		t.Fatal(err)
	}
	commit("delete")
	findings, _ = ReviewRuns(store).ReviewRunHistoryFindings()
	if !strings.Contains(strings.Join(findings, "\n"), "D\t.pose/review-runs/"+f.run.RunID+".transcript") {
		t.Fatalf("a move whose destination is gone was taken for a move: %v", findings)
	}
}

// R2, R3: a scope's read holds its own runs and losses, never another
// scope's; a run kept under another bundle than its own is a loss.
func TestAScopeReadsOnlyItsOwnKeyedRuns(t *testing.T) {
	withKeyedEvidence(t)
	f := provenanceRunFixture(t, "openai", "review-model")
	other := filepath.Join(f.store.Root, ".pose/evidence/spec/other/rvb-00000000000000aa/runs/rrn-00000000000000bb")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, lost, err := ReviewRuns(f.store).ReadReviewRunsOfScope("spec:backend"); err != nil || len(lost) != 0 {
		t.Fatalf("another scope's loss reached this scope: %v %v", lost, err)
	}
	if _, lost, err := ReviewRuns(f.store).ReadReviewRuns(""); err != nil || !strings.Contains(strings.Join(lost, ";"), "missing run record rrn-00000000000000bb") {
		t.Fatalf("the global read missed a lost run: %v %v", lost, err)
	}
	if err := os.RemoveAll(filepath.Join(f.store.Root, ".pose/evidence/spec/other")); err != nil {
		t.Fatal(err)
	}
	// The run moved under a sibling bundle of its scope.
	from := filepath.Join(f.store.Root, filepath.FromSlash(path.Dir(f.run.Path)))
	sibling := filepath.Join(f.store.Root, ".pose/evidence/spec/backend/rvb-00000000000000cc/runs")
	if err := os.MkdirAll(sibling, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(from, filepath.Join(sibling, f.run.RunID)); err != nil {
		t.Fatal(err)
	}
	runs, lost, err := ReviewRuns(f.store).ReadReviewRunsOfScope("spec:backend")
	if err != nil || len(runs) != 0 || !strings.Contains(strings.Join(lost, ";"), f.run.RunID+" (kept with another bundle") {
		t.Fatalf("a run under another bundle: %d %v %v", len(runs), lost, err)
	}
}

// R2: a scope's read judges the continuations of its own runs; another
// scope's continuation is judged where every run is read. A closed spec lost
// its retained approval over another scope's continuations once runs were
// read by scope (found migrating pose-dist).
func TestAScopeJudgesOnlyItsOwnContinuations(t *testing.T) {
	withKeyedEvidence(t)
	f, _ := conclusionFixture(t)
	run := dispatchConclusion(t, f, "the typed conclusion")
	claim := filepath.Join(InstancePath(f.store.Root, reviewContinuationsDir), run.RunID+".json")
	if err := os.MkdirAll(filepath.Dir(claim), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(claim, []byte(`{"schema_version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, lost, err := ReviewRuns(f.store).ReadReviewRunsOfScope("spec:other"); err != nil || len(lost) != 0 {
		t.Fatalf("another scope's continuation was judged by this scope: %v %v", lost, err)
	}
	if _, lost, err := ReviewRuns(f.store).ReadReviewRunsOfScope("spec:backend"); err != nil || !strings.Contains(strings.Join(lost, "\n"), "continuation predecessor "+run.RunID) {
		t.Fatalf("the scope's own broken continuation was not judged: %v %v", lost, err)
	}
	if _, lost, err := ReviewRuns(f.store).ReadReviewRuns(""); err != nil || !strings.Contains(strings.Join(lost, "\n"), "continuation predecessor "+run.RunID) {
		t.Fatalf("every run's read did not judge it: %v %v", lost, err)
	}
}
