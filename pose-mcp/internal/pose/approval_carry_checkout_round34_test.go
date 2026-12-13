package pose

import "testing"

// Batch round 34, Checkout8: an ordinary run that sealed the bundle's own
// checkout commit binds the anchor as a batch-head run does; one that
// sealed some other commit, or a run of another bundle, binds nothing.
func TestAnOrdinaryRunBindsTheCheckoutItSealed(t *testing.T) {
	head := "1111111111111111111111111111111111111111"
	checkout := "2222222222222222222222222222222222222222"
	bundle := ReviewBundle{BundleID: "rvb-0123456789abcdef"}
	bundle.Payload.Subject.Head = head
	bundle.Payload.Subject.CheckoutHead = checkout
	if got := reviewedCheckoutOfRun(ReviewRun{BundleID: bundle.BundleID, SealedCommit: checkout}, bundle); got != checkout {
		t.Fatalf("Checkout8: an ordinary run's sealed checkout is not bound: %q", got)
	}
	if got := reviewedCheckoutOfRun(ReviewRun{BundleID: bundle.BundleID, SealedCommit: head}, bundle); got != "" {
		t.Fatalf("Checkout8: an ordinary run bound a commit other than the bundle's checkout: %q", got)
	}
	if got := reviewedCheckoutOfRun(ReviewRun{BundleID: "rvb-ffffffffffffffff", SealedCommit: checkout}, bundle); got != "" {
		t.Fatalf("Checkout8: another bundle's run bound the checkout: %q", got)
	}
	later := "3333333333333333333333333333333333333333"
	if got := reviewedCheckoutOfRun(ReviewRun{BundleID: bundle.BundleID, SealedCommit: later, CheckoutBasis: CheckoutBasisBatchHead}, bundle); got != later {
		t.Fatalf("a batch-head run's checkout is not bound: %q", got)
	}
}
