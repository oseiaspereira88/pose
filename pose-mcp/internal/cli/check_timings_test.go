package cli

import (
	"bytes"
	"strings"
	"testing"
)

// Spec pose-check-strict-remaining-cost-measured R1: --timings reports every
// phase on stderr and leaves stdout as it was.
func TestCheckTimingsReportsEveryPhase(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	var plain, plainErr, timed, timedErr bytes.Buffer
	plainCode := cmdCheck(root, []string{"--tolerant"}, &plain, &plainErr)
	timedCode := cmdCheck(root, []string{"--tolerant", "--timings"}, &timed, &timedErr)
	if plainCode != timedCode || plain.String() != timed.String() {
		t.Fatalf("--timings changed the verdict or stdout: %d/%d\n%s\n---\n%s", plainCode, timedCode, plain.String(), timed.String())
	}
	for _, phase := range []string{"checkRequiredStructure", "checkSchemaVersion", "checkReferences", "checkValidationMatrix", "checkIndexGeneration", "checkTaskMap", "checkSpecs", "checkReviewCloseout", "checkArtifactContracts", "checkDeliveryContracts", "checkChangelogs", "checkReleasePolicy", "checkReadyTransitions", "checkCapabilities", "checkSettings", "checkStaleInstance", "checkDocs", "checkCommandReference"} {
		if !strings.Contains(timedErr.String(), "timing "+phase+" ") {
			t.Fatalf("no timing for %s:\n%s", phase, timedErr.String())
		}
	}
	if strings.Contains(plainErr.String(), "timing ") {
		t.Fatalf("timings printed without --timings:\n%s", plainErr.String())
	}
}
