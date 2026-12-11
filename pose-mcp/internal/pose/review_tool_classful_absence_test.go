package pose

import (
	"strings"
	"testing"
)

// Batch round 26, N7-BR18-ClassfulAbsence: a class-declaring tool citing
// absent evidence is told when nothing sealed could answer it.
func TestAClassfulToolIsToldNothingSealedAnswersIt(t *testing.T) {
	tool := ReviewPlanTool{ID: "unit", Component: "pose-mcp", EvidenceClasses: []string{"test"}}
	cite := ReviewToolDisposition{ID: "unit", Component: "pose-mcp", Disposition: "passed", Evidence: "test:missing"}
	none := map[string]ReviewBundleEvidence{"lint:x": {ID: "lint:x", Module: "pose-mcp", EvidenceClass: "lint", Outcome: "pass"}}
	if got := reviewToolEvidenceBlocker(tool, cite, none); !strings.Contains(got, "absent from the sealed bundle") || !strings.Contains(got, "no citation can pass") {
		t.Fatalf("the blocker does not say nothing sealed answers the tool: %s", got)
	}
	some := map[string]ReviewBundleEvidence{"test:other": {ID: "test:other", Module: "pose-mcp", EvidenceClass: "test", Outcome: "pass"}}
	if got := reviewToolEvidenceBlocker(tool, cite, some); !strings.Contains(got, "absent from the sealed bundle") || strings.Contains(got, "no citation can pass") {
		t.Fatalf("the blocker says nothing answers a tool sealed evidence answers: %s", got)
	}
}
