package cli

import (
	"reflect"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 28, Round9PathFailurePatchCharge and Round9PublicationEvidence:
// through the production collector, a spec whose path list cannot be read
// fails before any of its patches is streamed, and every other spec's
// published change set is the one a run without that failure publishes.
func TestAPathListFailureIsLocalToItsSpec(t *testing.T) {
	root := laterRemovalFixture(t)
	collect := func() (map[string]posemodel.ChangeSet, map[string]string, map[string]bool) {
		t.Helper()
		requested := map[string]bool{}
		defer func(old func(map[string]bool)) { trailerPatchesRequested = old }(trailerPatchesRequested)
		trailerPatchesRequested = func(toRead map[string]bool) {
			for spec, read := range toRead {
				requested[spec] = read
			}
		}
		_, _, sets, _, _, gaps, err := collectArtifactGraphInputsWithGapsIn(posemodel.NativeFiles(), root)
		if err != nil {
			t.Fatal(err)
		}
		bySpec := map[string]posemodel.ChangeSet{}
		for _, set := range sets {
			bySpec[set.Spec] = set
		}
		return bySpec, gaps, requested
	}
	full, fullGaps, _ := collect()
	if _, ok := full["alpha"]; !ok || fullGaps["alpha"] != "" {
		t.Fatalf("fixture: alpha did not publish without the failure: %v", fullGaps)
	}
	// alpha's single commit lists three paths; every other spec's lists two.
	defer func(old int) { trailerPathListLimit = old }(trailerPathListLimit)
	trailerPathListLimit = 50
	cut, cutGaps, requested := collect()
	if _, ok := cut["alpha"]; ok || !strings.Contains(cutGaps["alpha"], "could not be read") {
		t.Fatalf("Round9PathFailurePatchCharge: alpha's path failure was not its gap: %v", cutGaps)
	}
	if requested["alpha"] {
		t.Fatal("Round9PathFailurePatchCharge: alpha's patches were streamed after its path list failed")
	}
	for spec, set := range full {
		if spec == "alpha" {
			continue
		}
		if !reflect.DeepEqual(cut[spec], set) {
			t.Fatalf("Round9PublicationEvidence: %s published\n%+v\nwith alpha's failure, and\n%+v\nwithout", spec, cut[spec], set)
		}
	}
}
