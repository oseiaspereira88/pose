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
	brief, err := Briefs(store).RenderReviewBrief(bundle.BundleID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if brief.TemplateVersion != reviewBriefTemplateDraftRules {
		t.Fatalf("template %s", brief.TemplateVersion)
	}
	for _, want := range []string{
		"(n) a `validate` tool is answered by the sealed evidence and is not run in this review",
		"check the disposition with `pose review draft-check` on a draft whose decision is `approved`",
		"the draft requests changes and records the tool `failed` with a `rationale` naming the result that is missing",
		// Batch review N1: only a refusal naming the validate tool says its
		// evidence is missing. N2: the allowed not-used and deferred answers
		// carry no evidence.
		// Brief 18 (spec pose-review-brief-18-names-the-refusal-cause): a
		// refusal of the disposition or citation is corrected by redoing it
		// (R1); check:validate needs a sealed pass of the component (R4); each
		// draft-check reason names its rule (R2).
		"is corrected by redoing that disposition or citation and checking again",
		"only a refusal that says no passing sealed result of its component exists says its evidence is missing",
		"passes only when a passing result of its component is sealed",
		"Each reason names what it refuses and the rule above that refuses it",
		"a refusal about another criterion, tool or an earlier round's finding says nothing about the `validate` tool",
		"a `not-used` or `deferred` answer these rules allow carries a `rationale` and no `evidence`;",
		"otherwise (a `validate` tool excepted, which rule (n) answers) `command:` followed by the command you ran;",
		"that this review cannot run the matrix is not a finding",
		"a tool listed as required must be run and `passed`, except a `validate` tool, which rule (n) answers,",
		"`pose validate` is the exception: this review answers it with the sealed evidence listed below and does not run it (rule (n)).",
	} {
		if !strings.Contains(brief.Text, want) {
			t.Fatalf("the brief lacks %q:\n%s", want, brief.Text)
		}
	}
	// Every validate row carries the annotation, every other row lacks it,
	// and each sealed result names its module (review round 3).
	validateRows := 0
	inTools := false
	for _, row := range strings.Split(brief.Text, "\n") {
		switch {
		case strings.HasPrefix(row, "## "):
			inTools = row == "## Tools the plan requires"
		case inTools && strings.HasPrefix(row, "- "):
			marked := strings.Contains(row, "; answered by the sealed evidence of its component, not run here")
			if strings.HasPrefix(row, "- validate") != marked {
				t.Fatalf("tool row %q marked=%v", row, marked)
			}
			if marked {
				validateRows++
			}
		}
	}
	if validateRows == 0 {
		t.Fatalf("fixture: the plan has no validate tool:\n%s", brief.Text)
	}
	for _, e := range bundle.Payload.Evidence {
		if !strings.Contains(brief.Text, "- "+e.EvidenceClass+":"+e.ID+" "+orNone(e.Outcome)+" (module "+orNone(e.Module)+")") {
			t.Fatalf("sealed result %s:%s lacks its module:\n%s", e.EvidenceClass, e.ID, brief.Text)
		}
	}
	earlier, err := renderReviewBriefAs(Briefs(store).renderReviewBriefPinned, bundle.BundleID, ReviewBriefKindReview, "", reviewBriefTemplateAcceptedLimits)
	if err != nil {
		t.Fatal(err)
	}
	for _, absent := range []string{"(n) a `validate` tool", "not run here", "`pose validate` is the exception"} {
		if strings.Contains(earlier.Text, absent) {
			t.Fatalf("review-brief/11 changed its text: %q", absent)
		}
	}
}

// Review round 4: the /12 text round 1 was sent renders as a variant that
// reports itself, in the record and in the text, as review-brief/12.
func TestTheFirstRoundVariantReportsReviewBrief12(t *testing.T) {
	store, bundle := briefFixture(t)
	brief, err := renderReviewBriefAs(Briefs(store).renderReviewBriefPinned, bundle.BundleID, ReviewBriefKindReview, "", reviewBriefTemplateSealedValidationFirstRound)
	if err != nil {
		t.Fatal(err)
	}
	if brief.TemplateVersion != reviewBriefTemplateSealedValidation || !strings.Contains(brief.Text, "- template: review-brief/12\n") || strings.Contains(brief.Text, "round-1") {
		t.Fatalf("the variant reports %s:\n%s", brief.TemplateVersion, brief.Text)
	}
}

// Batch review round 3, S1: the current template says again that the matrix
// declares no check for a tool's component, as /14 and /15 did; /16 keeps
// rendering as it did.
func TestTheCurrentBriefNamesMissingProducerCoverage(t *testing.T) {
	bundle := fixedBriefBundle()
	bundle.Payload.Plan.Tools = append(bundle.Payload.Plan.Tools, ReviewPlanTool{ID: "validate", Component: "core", Requiredness: "required", Args: []string{"pose", "validate"}, ProducerCoverage: "none"})
	current := renderReviewBriefBody(bundle, ReviewBriefKindReview, reviewBriefTemplateProducerCoverage, "", nil, nil, true, nil)
	if !strings.Contains(current, "the validation matrix declares no check for its component") {
		t.Fatalf("the current brief omits the missing producer coverage:\n%s", current)
	}
	earlier := renderReviewBriefBody(bundle, ReviewBriefKindReview, reviewBriefTemplateValidateRefusal, "", nil, nil, true, nil)
	if strings.Contains(earlier, "the validation matrix declares no check for its component") {
		t.Fatal("review-brief/16 changed how it renders")
	}
}
