package pose

import (
	"strings"
	"testing"
)

// Round 21, BR18-EmptyKindBranches: the goldens give every adjudication a
// question and every smoke a requirement, so the sentences a brief renders
// when the scope records none are asserted here.
func TestTheKindBriefsNameAnEmptyList(t *testing.T) {
	adjudication := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindAdjudication, adjudicationBriefTemplateTyped, "", nil, nil, false, nil)
	if !strings.Contains(adjudication, "The scope records no decision and no requirement. Report that there is nothing to adjudicate and stop.") {
		t.Fatalf("an adjudication without questions does not say so:\n%s", adjudication)
	}
	smoke := renderReviewBriefBody(fixedBriefBundle(), ReviewBriefKindSmoke, smokeBriefTemplateTyped, "", &smokeScript{}, nil, false, nil)
	if !strings.Contains(smoke, "- none recorded in the spec; report that and stop.") {
		t.Fatalf("a smoke without requirements does not say so:\n%s", smoke)
	}
}
