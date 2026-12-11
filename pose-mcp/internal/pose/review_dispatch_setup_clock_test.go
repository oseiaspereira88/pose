package pose

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Batch round 14 of pose-review-dispatch-materializes-sealed-gitlinks, N3:
// the sealed checkout is verified on the setup clock, and a setup that ended
// before the reviewer starts never launches it.
func TestAnExpiredSetupNeverLaunchesTheReviewer(t *testing.T) {
	f := provenanceRunFixture(t, "openai", "probe-model")
	plan, err := f.store.PlanReviewDispatch(f.bundle.BundleID, "review", "fixture labelled notes", "fake", "probe")
	if err != nil {
		t.Fatal(err)
	}
	saved := duringSealedCheckoutVerification
	defer func() { duringSealedCheckoutVerification = saved }()
	duringSealedCheckoutVerification = func(stopSetup func()) { stopSetup() }
	// The adapter's own output is the execution signal, not the
	// reservation OnStart observes (batch round 27, GL15-LaunchFixture): the
	// fixture's adapter prints its draft as soon as it runs.
	r, err := f.store.RunReviewDispatchContext(context.Background(), plan, time.Now)
	if r.Output != "" {
		t.Fatalf("GL15-LaunchFixture: the adapter executed after the setup ended: %q %v", r.Output, err)
	}
	if r.Status != ReviewRunFailed || !strings.Contains(r.Failure, "setup ended") {
		t.Fatalf("an ended setup was not refused: status=%s failure=%q err=%v", r.Status, r.Failure, err)
	}
}

// Batch round 15, gitlinks N3: a setup that ends while the baseline
// snapshot is taken does not start the adapter.
func TestASetupEndedDuringTheBaselineNeverLaunchesTheReviewer(t *testing.T) {
	f := provenanceRunFixture(t, "openai", "probe-model")
	plan, err := f.store.PlanReviewDispatch(f.bundle.BundleID, "review", "fixture labelled notes", "fake", "probe")
	if err != nil {
		t.Fatal(err)
	}
	saved := duringBaselineSnapshot
	defer func() { duringBaselineSnapshot = saved }()
	duringBaselineSnapshot = func(stopSetup func()) { stopSetup() }
	r, err := f.store.RunReviewDispatchContext(context.Background(), plan, time.Now)
	if r.Status != ReviewRunFailed || !strings.Contains(r.Failure, "setup ended") || r.Output != "" {
		t.Fatalf("the adapter started past the setup: status=%s failure=%q err=%v", r.Status, r.Failure, err)
	}
}

// Batch round 27, GL15-SetupClock: a setup that ends during the checkout
// verification takes no baseline snapshot.
func TestASetupEndedDuringVerificationTakesNoBaseline(t *testing.T) {
	f := provenanceRunFixture(t, "openai", "probe-model")
	plan, err := f.store.PlanReviewDispatch(f.bundle.BundleID, "review", "fixture labelled notes", "fake", "probe")
	if err != nil {
		t.Fatal(err)
	}
	savedVerify, savedBaseline := duringSealedCheckoutVerification, duringBaselineSnapshot
	defer func() { duringSealedCheckoutVerification, duringBaselineSnapshot = savedVerify, savedBaseline }()
	duringSealedCheckoutVerification = func(stopSetup func()) { stopSetup() }
	baseline := false
	duringBaselineSnapshot = func(func()) { baseline = true }
	r, _ := f.store.RunReviewDispatchContext(context.Background(), plan, time.Now)
	if baseline {
		t.Fatalf("GL15-SetupClock: the baseline was taken after the setup ended: %+v", r.Failure)
	}
	if r.Status != ReviewRunFailed || !strings.Contains(r.Failure, "setup ended") {
		t.Fatalf("an ended setup was not refused: %s %q", r.Status, r.Failure)
	}
}
