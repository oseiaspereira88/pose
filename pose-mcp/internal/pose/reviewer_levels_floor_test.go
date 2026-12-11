package pose

import "testing"

// Batch round 26, N35: a different-actor plan's floor is at least model,
// whatever weaker floor it declares, as verification requires.
func TestADifferentActorPlanFloorIsAtLeastModel(t *testing.T) {
	for _, tc := range []struct {
		floor, independence, want string
	}{
		{"", "", ReviewerLevelSession},
		{"", "different-actor", ReviewerLevelModel},
		{ReviewerLevelSession, "different-actor", ReviewerLevelModel},
		{ReviewerLevelVendor, "different-actor", ReviewerLevelVendor},
		{ReviewerLevelSession, "same-actor-separate-execution", ReviewerLevelSession},
	} {
		if got := PlanReviewerFloor(ReviewBundlePlan{ReviewerFloor: tc.floor, Independence: tc.independence}); got != tc.want {
			t.Errorf("N35: floor %q with %q: %s, want %s", tc.floor, tc.independence, got, tc.want)
		}
	}
}
