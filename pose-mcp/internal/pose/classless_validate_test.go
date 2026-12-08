package pose

import (
	"strings"
	"testing"
)

// Batch round 15 of pose-review-validate-answered-by-sealed-results, N1: a
// classless validate tool answered with check:validate needs a passing
// sealed result of its component; a sibling's result or none is refused.
func TestCheckValidateNeedsAPassingResultOfItsComponent(t *testing.T) {
	tools := []ReviewPlanTool{{ID: "validate", Component: "api"}}
	answer := []ReviewToolDisposition{{ID: "validate", Component: "api", Disposition: "passed", Evidence: "check:validate"}}
	for name, tc := range map[string]struct {
		sealed  map[string]ReviewBundleEvidence
		refused bool
	}{
		"none":    {map[string]ReviewBundleEvidence{}, true},
		"sibling": {map[string]ReviewBundleEvidence{"unit:v": {ID: "v", Module: "web", Outcome: "pass"}}, true},
		"failing": {map[string]ReviewBundleEvidence{"unit:v": {ID: "v", Module: "api", Outcome: "fail"}}, true},
		"own":     {map[string]ReviewBundleEvidence{"unit:v": {ID: "v", Module: "api", Outcome: "pass"}}, false},
	} {
		got := classlessValidateBlockers(tools, answer, tc.sealed)
		if (len(got) > 0) != tc.refused || (tc.refused && !strings.Contains(got[0], "no passing sealed result")) {
			t.Errorf("%s: %v", name, got)
		}
	}
	if got := classlessValidateBlockers([]ReviewPlanTool{{ID: "validate", Component: "api", EvidenceClasses: []string{"unit"}}}, answer, nil); len(got) != 0 {
		t.Errorf("a tool listing classes is held by the class rules, not this one: %v", got)
	}
	for _, id := range governingContractsAtSeal() {
		if id == "validate-sealed-result" {
			return
		}
	}
	t.Fatal("a bundle sealed now is not governed by the contract")
}
