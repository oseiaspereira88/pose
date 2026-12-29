package pose

import (
	"testing"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 26, N35: a different-actor plan's floor is at least model,
// whatever weaker floor it declares, as verification requires.
func TestADifferentActorPlanFloorIsAtLeastModel(t *testing.T) {
	for _, tc := range []struct {
		floor, independence, want string
	}{
		{"", "", settingapi.ReviewerLevelSession},
		{"", "different-actor", settingapi.ReviewerLevelModel},
		{settingapi.ReviewerLevelSession, "different-actor", settingapi.ReviewerLevelModel},
		{settingapi.ReviewerLevelVendor, "different-actor", settingapi.ReviewerLevelVendor},
		{settingapi.ReviewerLevelSession, "same-actor-separate-execution", settingapi.ReviewerLevelSession},
	} {
		if got := PlanReviewerFloor(ReviewBundlePlan{ReviewerFloor: tc.floor, Independence: tc.independence}); got != tc.want {
			t.Errorf("N35: floor %q with %q: %s, want %s", tc.floor, tc.independence, got, tc.want)
		}
	}
}

// Batch round 26, N33 and N34: a governed kind's planned floor counts a
// mapped legacy independence and adopted delegation's implicit model floor.
func TestThePlannedFloorOfEveryGovernedKind(t *testing.T) {
	p := ReviewPolicy{DelegatedReview: true, Profiles: map[string]string{"spec": "spec-closeout@1", "milestone": "m@1"},
		ReviewerIndependence: map[string]string{"roadmap": "same-actor-separate-execution"}}
	if got := p.PlannedReviewerFloor("spec"); got != settingapi.ReviewerLevelModel {
		t.Fatalf("N34: an adopted kind without a floor plans %q, want model", got)
	}
	if got := p.PlannedReviewerFloor("roadmap"); got != settingapi.ReviewerLevelSession {
		t.Fatalf("a mapped legacy independence plans %q, want session", got)
	}
	if kinds := p.GovernedReviewKinds(); len(kinds) != 3 {
		t.Fatalf("N33: governed kinds %v", kinds)
	}
	if floor := p.StrongestPlannedReviewerFloor(); floor != settingapi.ReviewerLevelModel {
		t.Fatalf("N33: the settings floor scan ignored the implicit model floor: %q", floor)
	}
}
