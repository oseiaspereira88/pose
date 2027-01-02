package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-follow-ups-judged-on-merit R1: a conclusion lists the run's
// follow-ups — not its blockers; one that cites an accepted limit with the
// limit it cites — and tells whoever reads it, in text and in JSON, to judge each on
// its merit and fix now the ones clearly worth it.
func TestConclusionListsFollowUpsWithTheMeritGuidance(t *testing.T) {
	t.Parallel()
	draft := posemodel.ReviewDraft{Schema: posemodel.ReviewDraftSchema, Decision: "approved", Findings: []posemodel.ReviewDraftFinding{
		{ID: "F1", Severity: "low", Disposition: "follow-up", File: "a.go", Line: 3, Summary: "name the bound", Action: "x", Owner: "@o", ReviewBy: "2027-01-31"},
		{ID: "F2", Severity: "medium", Disposition: "blocker", Summary: "fixed already"},
		{ID: "F3", Severity: "low", Disposition: "follow-up", Limit: "L1", Summary: "inside the limit"},
	}}
	raw, _ := json.Marshal(draft)
	followUps := draftFollowUps("decision: approved\n```pose-draft\n" + string(raw) + "\n```\n")
	// Round 12, N2: a follow-up that cites a limit is listed with it.
	if len(followUps) != 2 || followUps[0].ID != "F1" || followUps[1].ID != "F3" || !strings.Contains(followUps[1].Summary, "cites limit L1") {
		t.Fatalf("follow-ups = %+v, want F1 and F3 with its limit", followUps)
	}
	c := posemodel.ReviewConclusion{RunID: "rrn-1", State: posemodel.ReviewConclusionRecorded, Decision: "approved"}
	var out, errOut bytes.Buffer
	printReviewConclusion(&out, &errOut, false, c, true, followUps)
	text := out.String() + errOut.String()
	if !strings.Contains(text, "F1 low a.go:3 — name the bound") || !strings.Contains(text, "judge each on its merit") {
		t.Fatalf("the text conclusion lacks the follow-up or the guidance:\n%s", text)
	}
	out.Reset()
	printReviewConclusion(&out, &errOut, true, c, true, followUps)
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc["run_id"] != "rrn-1" || doc["follow_ups"] == nil || !strings.Contains(doc["follow_up_guidance"].(string), "merit") {
		t.Fatalf("the JSON conclusion lacks its fields, follow-ups or guidance: %v", doc)
	}
	out.Reset()
	printReviewConclusion(&out, &errOut, true, c, true, nil)
	if strings.Contains(out.String(), "follow_up") {
		t.Fatalf("a conclusion without follow-ups carries the guidance: %s", out.String())
	}
}

// Batch round 14 of pose-follow-ups-judged-on-merit, delegate-json-fields: a
// completed review's delegate --json document carries its follow-ups and the
// guidance; another purpose's does not.
func TestTheDelegateDocumentListsTheFollowUps(t *testing.T) {
	t.Parallel()
	draft := posemodel.ReviewDraft{Schema: posemodel.ReviewDraftSchema, Decision: "approved", Findings: []posemodel.ReviewDraftFinding{
		{ID: "F1", Severity: "low", Disposition: "follow-up", File: "a.go", Line: 3, Summary: "name the bound", Action: "x", Owner: "@o", ReviewBy: "2027-01-31"},
	}}
	raw, _ := json.Marshal(draft)
	run := posemodel.ReviewRun{RunID: "rrn-1", Status: posemodel.ReviewRunCompleted, Purpose: posemodel.DelegationPurposeReview, Output: "decision: approved\n```pose-draft\n" + string(raw) + "\n```\n"}
	var out, errOut bytes.Buffer
	delegatePrintRun(&out, &errOut, true, "review", run, nil, posemodel.ReviewConclusionRecorded)
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("stdout is not one JSON document: %v %s", err, out.String())
	}
	if doc["follow_ups"] == nil || !strings.Contains(doc["follow_up_guidance"].(string), "merit") {
		t.Fatalf("the delegate document lacks the follow-ups or the guidance: %v", doc)
	}
	out.Reset()
	run.Purpose = posemodel.DelegationPurposeTask
	delegatePrintRun(&out, &errOut, true, "run", run, nil, posemodel.ReviewConclusionRecorded)
	if strings.Contains(out.String(), "follow_up") {
		t.Fatalf("a non-review run lists follow-ups: %s", out.String())
	}
	// Batch round 15, merit N1: without a recorded conclusion the findings
	// are unverified and take no merit guidance.
	out.Reset()
	run.Purpose = posemodel.DelegationPurposeReview
	delegatePrintRun(&out, &errOut, true, "review", run, nil, "")
	doc = nil
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil || doc["follow_up_guidance"] != nil || doc["follow_ups_unverified"] != true {
		t.Fatalf("an unconcluded review carries the merit guidance: %v %s", err, out.String())
	}
	out.Reset()
	run.Purpose = posemodel.DelegationPurposeTask
	delegatePrintRun(&out, &errOut, true, "run", run, nil, "")
	if strings.Contains(out.String(), "follow_up") {
		t.Fatalf("a non-review run lists follow-ups: %s", out.String())
	}
}

// Batch round 14, finding-text-controls: a reviewer's text cannot add lines
// or send terminal controls through the follow-up list.
func TestFollowUpTextIsEscaped(t *testing.T) {
	t.Parallel()
	draft := posemodel.ReviewDraft{Schema: posemodel.ReviewDraftSchema, Decision: "approved", Findings: []posemodel.ReviewDraftFinding{
		{ID: "F1", Severity: "low", Disposition: "follow-up", File: "a.go", Summary: "first\nsecond \x1b[31mred", Action: "x", Owner: "@o", ReviewBy: "2027-01-31"},
	}}
	raw, _ := json.Marshal(draft)
	followUps := draftFollowUps("decision: approved\n```pose-draft\n" + string(raw) + "\n```\n")
	if len(followUps) != 1 || strings.ContainsAny(followUps[0].Summary, "\n\x1b") || !strings.Contains(followUps[0].Summary, `first\nsecond \x1b[31mred`) {
		t.Fatalf("the follow-up text was not escaped: %+v", followUps)
	}
}

// Batch round 14, refusal-merit-guidance: a refused conclusion leaves the
// draft unverified, so its follow-ups are labelled so and the merit guidance
// is not given; a recorded one lists them with the guidance.
func TestARefusedConclusionListsUnverifiedFollowUps(t *testing.T) {
	t.Parallel()
	draft := posemodel.ReviewDraft{Schema: posemodel.ReviewDraftSchema, Decision: "approved", Findings: []posemodel.ReviewDraftFinding{
		{ID: "F1", Severity: "low", Disposition: "follow-up", File: "a.go", Summary: "name the bound", Action: "x", Owner: "@o", ReviewBy: "2027-01-31"},
	}}
	raw, _ := json.Marshal(draft)
	run := posemodel.ReviewRun{RunID: "rrn-1", Output: "decision: approved\n```pose-draft\n" + string(raw) + "\n```\n"}
	var out, errOut bytes.Buffer
	printDelegateConclusion(&out, &errOut, posemodel.ReviewConclusion{State: posemodel.ReviewConclusionRefused, Reasons: []string{"probe"}}, run)
	text := out.String() + errOut.String()
	if !strings.Contains(text, "unverified draft follow-up F1") || strings.Contains(text, "merit") {
		t.Fatalf("a refused conclusion presented its draft as verified:\n%s", text)
	}
	out.Reset()
	errOut.Reset()
	printDelegateConclusion(&out, &errOut, posemodel.ReviewConclusion{State: posemodel.ReviewConclusionRecorded}, run)
	text = out.String() + errOut.String()
	if strings.Contains(text, "unverified") || !strings.Contains(text, "follow-up F1") || !strings.Contains(text, "merit") {
		t.Fatalf("a recorded conclusion lost its follow-ups or guidance:\n%s", text)
	}
}
