package pose

import (
	"strings"
	"testing"
)

// Spec pose-review-validate-answered-by-sealed-results R2: a `validate`
// disposition follows the sealed result it cites; a review that cannot run
// the matrix does not overturn it.
func TestValidateDispositionFollowsTheSealedResultItCites(t *testing.T) {
	root := t.TempDir()
	tools := []ReviewPlanTool{{ID: "validate", Requiredness: "required", EvidenceClasses: []string{"unit"}, Component: "pose-mcp"}}
	sealed := map[string]ReviewBundleEvidence{
		"unit:pose-mcp/go/test":  {ID: "pose-mcp/go/test", Module: "pose-mcp", Check: "test", EvidenceClass: "unit", Outcome: "pass"},
		"unit:pose-mcp/go/flaky": {ID: "pose-mcp/go/flaky", Module: "pose-mcp", Check: "flaky", EvidenceClass: "unit", Outcome: "fail"},
	}
	for name, c := range map[string]struct {
		disposition, evidence string
		refused               bool
	}{
		"passed citing a pass": {"passed", "unit:pose-mcp/go/test", false},
		"failed citing a pass": {"failed", "unit:pose-mcp/go/test", true},
		"passed citing a fail": {"passed", "unit:pose-mcp/go/flaky", true},
		"failed citing a fail": {"failed", "unit:pose-mcp/go/flaky", false},
	} {
		_, blockers := evaluateReviewToolCoverageIn(NativeFiles(), root, tools, []ReviewToolDisposition{{ID: "validate", Component: "pose-mcp", Disposition: c.disposition, Evidence: c.evidence}}, sealed, true)
		contradicts := false
		for _, b := range blockers {
			if strings.Contains(b, "citing a sealed result") {
				contradicts = true
			}
		}
		if contradicts != c.refused {
			t.Errorf("%s: blockers %v", name, blockers)
		}
	}
	// Another tool keeps its rules: failed citing passing evidence is only
	// the ordinary failure.
	other := []ReviewPlanTool{{ID: "surface-check", Requiredness: "required", EvidenceClasses: []string{"unit"}, Component: "pose-mcp"}}
	_, blockers := evaluateReviewToolCoverageIn(NativeFiles(), root, other, []ReviewToolDisposition{{ID: "surface-check", Component: "pose-mcp", Disposition: "failed", Evidence: "unit:pose-mcp/go/test"}}, sealed, true)
	for _, b := range blockers {
		if strings.Contains(b, "citing a sealed result") {
			t.Fatalf("a tool other than validate got the sealed-result rule: %v", blockers)
		}
	}
}

// R1: the current brief states that a validate tool is answered by the
// sealed result and marks the tool so.
func TestTheBriefAnswersValidateWithTheSealedResult(t *testing.T) {
	store, bundle := briefFixture(t)
	brief, err := store.RenderReviewBrief(bundle.BundleID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if brief.TemplateVersion != reviewBriefTemplateSealedValidation {
		t.Fatalf("template %s", brief.TemplateVersion)
	}
	if !strings.Contains(brief.Text, "(n) a `validate` tool is answered by the sealed validation result") {
		t.Fatalf("the brief does not state rule (n):\n%s", brief.Text)
	}
	hasValidate := false
	for _, tool := range bundle.Payload.Plan.Tools {
		if tool.ID == "validate" {
			hasValidate = true
		}
	}
	if hasValidate && !strings.Contains(brief.Text, "answered by the sealed validation result of its component, not run here") {
		t.Fatalf("the validate tool line is not marked:\n%s", brief.Text)
	}
	earlier, err := store.renderReviewBriefAs(bundle.BundleID, ReviewBriefKindReview, "", reviewBriefTemplateAcceptedLimits)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(earlier.Text, "(n) a `validate` tool") || strings.Contains(earlier.Text, "not run here") {
		t.Fatal("review-brief/11 changed its text")
	}
}
