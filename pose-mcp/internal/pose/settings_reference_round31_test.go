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
		"with two open specs a path both declare cannot link them",
		"A sink added later is also sent the events already in the journal",
		"An omitted or empty `kinds` delivers every kind",
		"a run that records no owner and stays quiet longer than the retention can lose its directory",
		"`POSE_CHECK_WORKERS` does not change it",
		"which this key alone accepts",
		"is read as 2,562,047",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the settings reference does not say %q", want)
		}
	}
	for _, stale := range []string{"uses the default and says so", "by the paths they touch", "A directory a live run uses is never collected"} {
		if strings.Contains(page, stale) {
			t.Errorf("the settings reference still says %q", stale)
		}
	}
}
