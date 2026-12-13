package pose

import "testing"

// Batch round 31, Seal: a seal of today's content under an implementation
// identity governs it wherever it sits in the history, so a carried proof
// does not stand on an older run's bundle.
func TestASealOfTodaysContentStopsACarriedProof(t *testing.T) {
	seal := func(id, head string, impl *ReviewBundleImplementation) ReviewBundle {
		b := ReviewBundle{BundleID: id}
		b.Payload.Scope.Ref = "spec:beta"
		b.Payload.Subject.PatchDigest = "sha256:" + head
		b.Payload.Implementation = impl
		digest, err := reviewBundlePayloadDigest(b.Payload)
		if err != nil {
			t.Fatal(err)
		}
		b.BundleDigest = digest
		return b
	}
	impl := &ReviewBundleImplementation{Vendor: "openai", Model: "m", Source: "declared"}
	old := seal("rvb-0000000000000001", "1111111111111111111111111111111111111111", impl)
	prepared := seal("", "2222222222222222222222222222222222222222", nil)
	newer := seal("rvb-0000000000000002", "2222222222222222222222222222222222222222", impl)
	other := seal("rvb-0000000000000003", "3333333333333333333333333333333333333333", impl)
	none := func(string) bool { return false }
	if !runBundleStillGoverns([]ReviewBundle{old, other}, old.BundleID, prepared, none) {
		t.Fatal("an unattested seal of other content stopped the carry")
	}
	if runBundleStillGoverns([]ReviewBundle{old, newer}, old.BundleID, prepared, none) {
		t.Fatal("Seal: a newer seal of today's content under an identity left the older run carried")
	}
	if runBundleStillGoverns([]ReviewBundle{newer, old}, old.BundleID, prepared, none) {
		t.Fatal("Seal: a seal of today's content behind the run's bundle in the lineage left it carried")
	}
}
