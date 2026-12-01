package pose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// sealedValidationFixture seals the backend fixture with a failing required
// result of module api beside the passing ones.
func sealedValidationFixture(t *testing.T, withFailure bool) ReviewBundle {
	t.Helper()
	root, store := reviewBundleFixture(t)
	if withFailure {
		path := filepath.Join(root, ".pose/indexes/delivery-integrity.json")
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var graph DeliveryIntegrityGraph
		if err := json.Unmarshal(raw, &graph); err != nil {
			t.Fatal(err)
		}
		graph.ValidationResults = append(graph.ValidationResults, DeliveryValidationResult{ID: "flaky-backend", Module: "api", Check: "go-flaky", EvidenceClass: "unit", Severity: "required", Outcome: "fail", GitHead: "head-resolved", ProvenanceDigest: graph.ProvenanceDigest})
		out, _ := json.MarshalIndent(graph, "", "  ")
		if err := os.WriteFile(path, out, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bundle, err := store.SealReviewBundle("spec:backend", time.Now().UTC().Truncate(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	return bundle
}

// Round 1: a failing required result is sealed apart from the evidence; it
// never supports a criterion.
func TestTheBundleSealsValidationFailuresApart(t *testing.T) {
	bundle := sealedValidationFixture(t, true)
	if len(bundle.Payload.ValidationFailures) != 1 || bundle.Payload.ValidationFailures[0].ID != "flaky-backend" {
		t.Fatalf("failures: %+v", bundle.Payload.ValidationFailures)
	}
	for _, ev := range bundle.Payload.Evidence {
		if ev.ID == "flaky-backend" {
			t.Fatal("a failing result was sealed as evidence")
		}
	}
	if clean := sealedValidationFixture(t, false); clean.Payload.ValidationFailures != nil {
		t.Fatalf("a bundle with no failure carries the field: %+v", clean.Payload.ValidationFailures)
	}
}

// R2 and round 1: a validate disposition follows the sealed results, under
// any decision; a command, another component or a missing ref answers
// nothing.
func TestValidateDispositionFollowsTheSealedResults(t *testing.T) {
	withFailure := sealedValidationFixture(t, true)
	clean := sealedValidationFixture(t, false)
	component := ""
	for _, tool := range clean.Payload.Plan.Tools {
		if tool.ID == "validate" {
			component = tool.Component
		}
	}
	for name, c := range map[string]struct {
		bundle                ReviewBundle
		disposition, evidence string
		refused               bool
	}{
		"passed citing a pass":           {clean, "passed", "unit:unit-backend", false},
		"failed citing a pass":           {clean, "failed", "unit:unit-backend", true},
		"passed beside a sealed failure": {withFailure, "passed", "unit:unit-backend", true},
		"failed citing a sealed failure": {withFailure, "failed", "unit:flaky-backend", false},
		"passed citing a sealed failure": {withFailure, "passed", "unit:flaky-backend", true},
		"passed citing a command":        {clean, "passed", "command:pose validate --strict", true},
		"failed citing nothing sealed":   {clean, "failed", "unit:absent", true},
	} {
		blockers := sealedValidationBlockers(c.bundle, []ReviewToolDisposition{{ID: "validate", Component: component, Disposition: c.disposition, Evidence: c.evidence}})
		if (len(blockers) > 0) != c.refused {
			t.Errorf("%s: blockers %v", name, blockers)
		}
	}
	if blockers := sealedValidationBlockers(clean, []ReviewToolDisposition{{ID: "surface-check", Disposition: "failed", Evidence: "unit:unit-backend"}}); len(blockers) != 0 {
		t.Fatalf("another tool got the validate rule: %v", blockers)
	}
}

// Round 1: a conclusion that requests changes is held to the rule too, in the
// preflight and in draft-check.
func TestARequestForChangesCannotOverturnTheSealedValidation(t *testing.T) {
	clean := sealedValidationFixture(t, false)
	component := ""
	for _, tool := range clean.Payload.Plan.Tools {
		if tool.ID == "validate" {
			component = tool.Component
		}
	}
	att := ReviewAttestation{BundleID: clean.BundleID, Decision: "changes-requested", Tools: []ReviewToolDisposition{{ID: "validate", Component: component, Disposition: "failed", Evidence: "unit:unit-backend"}}}
	if blockers := (Store{}).reviewApprovalAdmissionBlockers(clean, att, time.Now()); !strings.Contains(strings.Join(blockers, ";"), "sealed validation failure") {
		t.Fatalf("a request for changes overturned the sealed validation: %v", blockers)
	}
}

// R1: the current brief answers validate with the sealed results, lists the
// sealed failures, and exempts validate from the run-each-command rule.
func TestTheBriefAnswersValidateWithTheSealedResult(t *testing.T) {
	store, bundle := briefFixture(t)
	brief, err := store.RenderReviewBrief(bundle.BundleID, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if brief.TemplateVersion != reviewBriefTemplateSealedValidation {
		t.Fatalf("template %s", brief.TemplateVersion)
	}
	for _, want := range []string{
		"(n) a `validate` tool is answered by the sealed validation results of its component",
		"must be run and `passed`, except a `validate` tool, which rule (n) answers,",
		"## Sealed validation failures",
		"`pose validate` is the exception: this review answers it with the sealed validation results",
	} {
		if !strings.Contains(brief.Text, want) {
			t.Fatalf("the brief lacks %q:\n%s", want, brief.Text)
		}
	}
	earlier, err := store.renderReviewBriefAs(bundle.BundleID, ReviewBriefKindReview, "", reviewBriefTemplateAcceptedLimits)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(earlier.Text, "(n) a `validate` tool") || strings.Contains(earlier.Text, "Sealed validation failures") {
		t.Fatal("review-brief/11 changed its text")
	}
}

// Round 1: draft-check holds a changes-requested draft to the rule.
func TestDraftCheckHoldsARequestForChangesToTheSealedValidation(t *testing.T) {
	_, store := reviewBundleFixture(t)
	bundle, err := store.SealReviewBundle("spec:backend", time.Now().UTC().Truncate(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := store.ReviewDraftContextFor(bundle)
	if err != nil {
		t.Fatal(err)
	}
	component := ""
	for _, tool := range bundle.Payload.Plan.Tools {
		if tool.ID == "validate" {
			component = tool.Component
		}
	}
	draft := map[string]any{
		"schema":   ReviewDraftSchema,
		"decision": "changes-requested",
		"findings": []any{},
		"tools":    []any{map[string]any{"id": "validate", "component": component, "disposition": "failed", "evidence": "unit:unit-backend"}},
	}
	raw, _ := json.Marshal(draft)
	reasons := store.CheckReviewDraftIn(ctx, "Review.\n\n```pose-draft\n"+string(raw)+"\n```\n", time.Now())
	if !strings.Contains(strings.Join(reasons, ";"), "sealed validation failure") {
		t.Fatalf("draft-check accepted a request for changes that overturns the sealed validation: %v", reasons)
	}
}
