package pose

import (
	"strings"
	"testing"
)

// Spec pose-review-validate-answered-by-sealed-results: the current brief
// answers validate with the sealed evidence, exempts it from rule (g) and
// from the run-each-command line, and review-brief/11 keeps its text.
func TestTheBriefAnswersValidateWithTheSealedEvidence(t *testing.T) {
	store, bundle := briefFixture(t)
	brief, err := store.RenderReviewBrief(bundle.BundleID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if brief.TemplateVersion != reviewBriefTemplateSealedValidation {
		t.Fatalf("template %s", brief.TemplateVersion)
	}
	for _, want := range []string{
		"(n) a `validate` tool is answered by the sealed evidence and is not run in this review",
		"that this review cannot run the matrix is not a finding",
		"a tool listed as required must be run and `passed`, except a `validate` tool, which rule (n) answers,",
		"`pose validate` is the exception: this review answers it with the sealed evidence listed below and does not run it (rule (n)).",
	} {
		if !strings.Contains(brief.Text, want) {
			t.Fatalf("the brief lacks %q:\n%s", want, brief.Text)
		}
	}
	for _, tool := range bundle.Payload.Plan.Tools {
		if tool.ID == "validate" && !strings.Contains(brief.Text, "answered by the sealed evidence of its component, not run here") {
			t.Fatalf("the validate tool line is not marked:\n%s", brief.Text)
		}
	}
	earlier, err := store.renderReviewBriefAs(bundle.BundleID, ReviewBriefKindReview, "", reviewBriefTemplateAcceptedLimits)
	if err != nil {
		t.Fatal(err)
	}
	for _, absent := range []string{"(n) a `validate` tool", "not run here", "`pose validate` is the exception"} {
		if strings.Contains(earlier.Text, absent) {
			t.Fatalf("review-brief/11 changed its text: %q", absent)
		}
	}
}
