package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Spec pose-follow-ups-judged-on-merit R1: a conclusion lists the run's
// follow-ups — not its blockers, nor findings inside a declared accepted
// limit — and tells whoever reads it, in text and in JSON, to judge each on
// its merit and fix now the ones clearly worth it.
func TestConclusionListsFollowUpsWithTheMeritGuidance(t *testing.T) {
	draft := posemodel.ReviewDraft{Schema: posemodel.ReviewDraftSchema, Decision: "approved", Findings: []posemodel.ReviewDraftFinding{
		{ID: "F1", Severity: "low", Disposition: "follow-up", File: "a.go", Line: 3, Summary: "name the bound", Action: "x", Owner: "@o", ReviewBy: "2027-01-31"},
		{ID: "F2", Severity: "medium", Disposition: "blocker", Summary: "fixed already"},
		{ID: "F3", Severity: "low", Disposition: "follow-up", Limit: "L1", Summary: "inside the limit"},
	}}
	raw, _ := json.Marshal(draft)
	followUps := draftFollowUps("decision: approved\n```pose-draft\n" + string(raw) + "\n```\n")
	// Round 12, N2: a follow-up that cites a limit is listed with it.
	if len(followUps) != 2 || followUps[0].ID != "F1" || followUps[1].ID != "F3" || !strings.Contains(followUps[1].Summary, "within limit L1") {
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
