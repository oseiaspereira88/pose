package pose

import (
	"strings"
	"testing"
)

// Batch round 31, Ref31 to Ref36: the settings reference says what the
// engine does with an invalid value, how groups are linked, what a sink
// receives, when a live directory can be collected, and which worker
// override reaches which command.
func TestTheSettingsReferenceStatesTheEnginesBehavior(t *testing.T) {
	page := strings.Join(strings.Fields(SettingsReferencePage()), " ")
	for _, want := range []string{
		"`pose settings` and `pose settings get` fail on an invalid value",
		"share at least a quarter of their declared artifacts",
		"with two open specs a path both declare does not link them in this first pass",
		"two open specs that share only one declared path still end up in one group",
		"a free lock with that owner published, its process no longer running, proves the run ended",
		"a free lock whose owner still runs keeps it",
		"such a directory is kept until it is removed by hand, however old it is",
		"A sink added later is also sent the events already in the journal",
		"An omitted or empty `kinds` delivers every kind",
		"a run that records no owner and stays quiet longer than the retention can lose its directory",
		"`POSE_CHECK_WORKERS` does not change it",
		"which this key alone accepts",
		"is read as 2,562,047",
		// D4 (batch round 36, N81): the authorized exception is declared.
		"a free lock beside an owner file that cannot be read, or names another run, keeps the directory until it is removed by hand",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the settings reference does not say %q", want)
		}
	}
	for _, stale := range []string{"only a dependency can", "a directory with an owner file is judged by this retention too", "uses the default and says so", "by the paths they touch", "A directory a live run uses is never collected"} {
		if strings.Contains(page, stale) {
			t.Errorf("the settings reference still says %q", stale)
		}
	}
}

// Batch round 34, settings N62: two open specs that share only one declared
// path, which the first pass leaves out, are joined by the second, as the
// reference says.
func TestTwoSpecsSharingOnlyACommonPathAreGrouped(t *testing.T) {
	specs := []Spec{{Slug: "alpha-one", Status: "in-progress"}, {Slug: "beta-two", Status: "in-progress"}}
	claims := []ArtifactClaim{{Spec: "alpha-one", Path: "shared.go"}, {Spec: "beta-two", Path: "shared.go"}, {Spec: "alpha-one", Path: "a.go"}, {Spec: "beta-two", Path: "b.go"}}
	groups, _ := ProposeReviewGroupsOf(6, specs, claims, "g")
	if len(groups) != 1 || strings.Join(groups[0].Members, "+") != "alpha-one+beta-two" {
		t.Fatalf("N62: the pair sharing only a common path is grouped as %+v", groups)
	}
}
