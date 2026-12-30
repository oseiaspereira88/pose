package pose

import (
	"encoding/json"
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
	if v, err := Verification(f.store).VerifyReviewBundle(f.bundle.Payload.Scope.Ref); err != nil || !v.Approved {
		t.Fatalf("retaining an earlier bundle's runs broke the approval: %+v %v", v.Blockers, err)
	}
}

// D1, L2: a run is judged by the rounds its brief stated; a finding that
// records retained after its dispatch carry is not part of them, and does
// not reopen its approval (review round 2: no live comparison of positional
// ids is sound).
func TestARetainedFindingTheRunWasNotBriefedWithLeavesTheApproval(t *testing.T) {
	f, _, _ := approvedOverKeptRuns(t, true)
	if v, err := Verification(f.store).VerifyReviewBundle(f.bundle.Payload.Scope.Ref); err != nil || !v.Approved {
		t.Fatalf("a retained finding changed what the run is judged by: %+v %v", v.Blockers, err)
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
	if conclusion, err := Conclusions(f.store).ConcludeReviewRun(run.RunID, f.key.Name, true, time.Now()); err != nil || conclusion.State != ReviewConclusionRecorded || conclusion.Attestation == "" {
		t.Fatalf("conclusion: %+v %v", conclusion, err)
	}
	if v, err := Verification(f.store).VerifyReviewBundle(f.bundle.Payload.Scope.Ref); err != nil || !v.Approved {
		t.Fatalf("the approval does not verify before the earlier runs are retained: %+v %v", v.Blockers, err)
	}

	for _, id := range earlier {
		moveRunRecords(t, f.store.Root, kept, id, true)
	}
	if round, err := Rounds(f.store).ReviewRoundOf(f.bundle); err != nil || round.Number != 2 {
		t.Fatalf("the retained runs do not move the derived round: %+v %v", round.Number, err)
	}
	return f, draftPath, kept
}

// writeDraft makes the fixture's reviewer return decision over bundle, with
// findings and, when prior is set, an account of the previous round.
func writeDraft(t *testing.T, path string, bundle ReviewBundle, decision string, findings []ReviewDraftFinding, prior []ReviewDraftPrior) {
	t.Helper()
	att := approvedBundleAttestation(bundle, "agent:reviewer")
	att.Decision = decision
	draft := ReviewDraft{Schema: ReviewDraftSchema, Decision: decision, Findings: findings, PriorFindings: prior}
	if draft.Findings == nil {
		draft.Findings = []ReviewDraftFinding{}
	}
	if len(prior) > 0 {
		draft.Sweep = "the whole subject"
	}
	for _, c := range att.Criteria {
		draft.Criteria = append(draft.Criteria, ReviewDraftCriterion{ID: c.ID, Disposition: c.Disposition, Evidence: c.Evidence, Rationale: c.Rationale})
	}
	for _, tool := range att.Tools {
		draft.Tools = append(draft.Tools, ReviewDraftTool{ID: tool.ID, Component: tool.Component, Disposition: tool.Disposition, Evidence: tool.Evidence, Rationale: tool.Rationale})
	}
	raw, _ := json.Marshal(draft)
	if err := os.WriteFile(path, []byte("decision: "+decision+"\n```pose-draft\n"+string(raw)+"\n```\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// nextBundle seals the scope again over a changed subject, a second after
// the last run, so the runs before it precede it in the round chain.
func nextBundle(t *testing.T, f *runProvenanceFixture, body string) {
	t.Helper()
	time.Sleep(1100 * time.Millisecond)
	writeReviewFixture(t, f.store.Root, "api/server.go", "package api\n\nfunc Ready() bool { return "+body+" }\n")
	f.bundle = resealAfter(t, *f)
}

func finding(severity string) []ReviewDraftFinding {
	return []ReviewDraftFinding{{ID: "N1", Severity: severity, Disposition: "blocker", File: "api/server.go", Line: 1, Summary: severity + " finding"}}
}

// Review round 1, N2: an older run without findings, retained after an
// approval that accounted for a round-1 finding, renumbers that finding; it is
// the same finding, and the approval stands.
func TestARetainedRunThatRenumbersABriefedFindingKeepsTheApproval(t *testing.T) {
	f, draftPath := conclusionFixture(t)
	older := f.run.RunID
	kept := t.TempDir()
	moveRunRecords(t, f.store.Root, kept, older, false)
	nextBundle(t, &f, "false")
	writeDraft(t, draftPath, f.bundle, "changes-requested", finding("low"), nil)
	dispatchConclusion(t, f, "round 1 with a finding")
	nextBundle(t, &f, "true && true")
	writeDraft(t, draftPath, f.bundle, "approved", nil, []ReviewDraftPrior{{ID: "R1-N1", Status: PriorFindingFixed, Evidence: "api/server.go:1"}})
	run := dispatchConclusion(t, f, "round 2 approves")
	if run.Round != 2 || len(run.DraftProblems) > 0 {
		t.Fatalf("the approving run: round %d problems %v", run.Round, run.DraftProblems)
	}
	if c, err := Conclusions(f.store).ConcludeReviewRun(run.RunID, f.key.Name, true, time.Now()); err != nil || c.Attestation == "" {
		t.Fatalf("conclusion: %+v %v", c, err)
	}
	moveRunRecords(t, f.store.Root, kept, older, true)
	if round, err := Rounds(f.store).ReviewRoundOf(f.bundle); err != nil || round.Number != 3 || len(round.Open) != 1 || round.Open[0].ID != "R2-N1" {
		t.Fatalf("the retained run does not renumber the finding: %+v %v", round, err)
	}
	if v, err := Verification(f.store).VerifyReviewBundle(f.bundle.Payload.Scope.Ref); err != nil || !v.Approved {
		t.Fatalf("a renumbered briefed finding broke the approval: %+v %v", v.Blockers, err)
	}
	// Review round 2, B3: the draft check of the run judges it as the
	// conclusion does.
	recorded, err := ReviewRuns(f.store).LoadProvenanceReviewRun(run.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if reasons, err := Drafts(f.store).CheckReviewDraft(run.RunID, recorded.Output, time.Now()); err != nil || len(reasons) > 0 {
		t.Fatalf("the draft check of the run differs from its conclusion: %v %v", reasons, err)
	}
}

// Review round 2, B1: retained runs that renumber a chain in which a later
// round closed a finding leave the approval standing.
func TestARetainedRunUnderAClosedFindingKeepsTheApproval(t *testing.T) {
	f, draftPath := conclusionFixture(t)
	older := f.run.RunID
	kept := t.TempDir()
	moveRunRecords(t, f.store.Root, kept, older, false)
	nextBundle(t, &f, "false")
	writeDraft(t, draftPath, f.bundle, "changes-requested", finding("low"), nil)
	dispatchConclusion(t, f, "round 1 reports N1")
	nextBundle(t, &f, "true && true")
	second := []ReviewDraftFinding{{ID: "N2", Severity: "low", Disposition: "blocker", File: "api/server.go", Line: 1, Summary: "another"}}
	writeDraft(t, draftPath, f.bundle, "changes-requested", second, []ReviewDraftPrior{{ID: "R1-N1", Status: PriorFindingFixed, Evidence: "api/server.go:1"}})
	dispatchConclusion(t, f, "round 2 closes R1-N1")
	nextBundle(t, &f, "!false")
	writeDraft(t, draftPath, f.bundle, "approved", nil, []ReviewDraftPrior{{ID: "R2-N2", Status: PriorFindingFixed, Evidence: "api/server.go:1"}})
	run := dispatchConclusion(t, f, "round 3 approves")
	if run.Round != 3 || len(run.DraftProblems) > 0 {
		t.Fatalf("the approving run: round %d problems %v", run.Round, run.DraftProblems)
	}
	if c, err := Conclusions(f.store).ConcludeReviewRun(run.RunID, f.key.Name, true, time.Now()); err != nil || c.Attestation == "" {
		t.Fatalf("conclusion: %+v %v", c, err)
	}
	moveRunRecords(t, f.store.Root, kept, older, true)
	if v, err := Verification(f.store).VerifyReviewBundle(f.bundle.Payload.Scope.Ref); err != nil || !v.Approved {
		t.Fatalf("a renumbered chain reopened a closed finding over the approval: %+v %v", v.Blockers, err)
	}
}

// Review rounds 1 and 2 (N1, B2): a later attempt of the earlier bundle,
// retained after the approval, reports a different finding under the same
// positional id; the run is still judged by what it was briefed with (L2).
func TestARetainedFindingWithABriefedIDLeavesTheApproval(t *testing.T) {
	f, draftPath := conclusionFixture(t)
	writeDraft(t, draftPath, f.bundle, "changes-requested", finding("low"), nil)
	dispatchConclusion(t, f, "round 1 with a low finding")
	time.Sleep(20 * time.Millisecond)
	writeDraft(t, draftPath, f.bundle, "changes-requested", finding("high"), nil)
	later := dispatchConclusion(t, f, "a later attempt with a high finding").RunID
	kept := t.TempDir()
	moveRunRecords(t, f.store.Root, kept, later, false)
	nextBundle(t, &f, "false")
	writeDraft(t, draftPath, f.bundle, "approved", nil, []ReviewDraftPrior{{ID: "R1-N1", Status: PriorFindingFixed, Evidence: "api/server.go:1"}})
	run := dispatchConclusion(t, f, "round 2 approves over the low finding")
	if run.Round != 2 || len(run.DraftProblems) > 0 {
		t.Fatalf("the approving run: round %d problems %v", run.Round, run.DraftProblems)
	}
	if c, err := Conclusions(f.store).ConcludeReviewRun(run.RunID, f.key.Name, true, time.Now()); err != nil || c.Attestation == "" {
		t.Fatalf("conclusion: %+v %v", c, err)
	}
	moveRunRecords(t, f.store.Root, kept, later, true)
	if v, err := Verification(f.store).VerifyReviewBundle(f.bundle.Payload.Scope.Ref); err != nil || !v.Approved {
		t.Fatalf("a retained attempt changed what the run is judged by: %+v %v", v.Blockers, err)
	}
}
