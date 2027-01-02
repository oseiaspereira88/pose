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
	t.Parallel()
	var b posemodel.ReviewBundle
	b.Payload.Implementation = &posemodel.ReviewBundleImplementation{Vendor: "anthropic", Model: "m", Principal: "agent:anthropic/m"}
	for independence, refused := range map[string]bool{"different-actor": true, "same-actor-separate-execution": true, "": false} {
		b.Payload.Plan.Independence = independence
		if why := signedReviewExecutionMissing(b, posemodel.ReviewBriefKindReview); (why != "") != refused || refused && !strings.Contains(why, "seal it again") {
			t.Errorf("N905 %q: %q", independence, why)
		}
	}
	b.Payload.Plan.Independence = "different-actor"
	// Batch round 33, N1002: a smoke run and an adjudication record no
	// authority claim and are not refused.
	for _, kind := range []string{posemodel.ReviewBriefKindSmoke, posemodel.ReviewBriefKindAdjudication} {
		if why := signedReviewExecutionMissing(b, kind); why != "" {
			t.Errorf("N1002: a %s was refused: %q", kind, why)
		}
	}
	b.Payload.Implementation.ExecutionDigest = "sha256:a"
	if why := signedReviewExecutionMissing(b, posemodel.ReviewBriefKindReview); why != "" {
		t.Errorf("a seal with its execution: %q", why)
	}
	b.Payload.Implementation = &posemodel.ReviewBundleImplementation{Vendor: posemodel.ImplementationUnknown}
	if why := signedReviewExecutionMissing(b, posemodel.ReviewBriefKindReview); why != "" {
		t.Errorf("an unknown lead is another check's: %q", why)
	}
}
