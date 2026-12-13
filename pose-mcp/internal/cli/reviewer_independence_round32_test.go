package cli

import (
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 32, N905: a bundle sealed with a known lead and no execution
// cannot give a signed review its authority claim, whatever vendor or model
// the reviewer has; the dispatch says so before any agent launches.
func TestASealWithoutExecutionIsRefusedBeforeLaunch(t *testing.T) {
	var b posemodel.ReviewBundle
	b.Payload.Implementation = &posemodel.ReviewBundleImplementation{Vendor: "anthropic", Model: "m", Principal: "agent:anthropic/m"}
	for independence, refused := range map[string]bool{"different-actor": true, "same-actor-separate-execution": true, "": false} {
		b.Payload.Plan.Independence = independence
		if why := signedReviewExecutionMissing(b); (why != "") != refused || refused && !strings.Contains(why, "seal it again") {
			t.Errorf("N905 %q: %q", independence, why)
		}
	}
	b.Payload.Plan.Independence = "different-actor"
	b.Payload.Implementation.ExecutionDigest = "sha256:a"
	if why := signedReviewExecutionMissing(b); why != "" {
		t.Errorf("a seal with its execution: %q", why)
	}
	b.Payload.Implementation = &posemodel.ReviewBundleImplementation{Vendor: posemodel.ImplementationUnknown}
	if why := signedReviewExecutionMissing(b); why != "" {
		t.Errorf("an unknown lead is another check's: %q", why)
	}
}
