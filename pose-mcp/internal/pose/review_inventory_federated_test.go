package pose

import "testing"

// Batch round 27, N807 and N802: the stores of one operation draw from one
// allowance whatever root they read, and a standalone store that took an
// allowance shares its transcript ledger across its reads.
func TestOneOperationHasOneAllowanceAcrossRoots(t *testing.T) {
	root, _ := d7ProbeCoordinatorRoot(t)
	other, _ := d7ProbeCoordinatorRoot(t)
	err := (Store{Root: root}).WithReviewCoordinator(func(shared Store) error {
		federated := Store{Root: other, FS: shared.FS}
		if a, b := reviewInventory(shared.fsys(), shared.inventory), reviewInventory(federated.fsys(), federated.inventory); a != b {
			t.Error("N807: a federated root opened an allowance of its own")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	standalone := Store{Root: root}.WithReviewInventory()
	first, err := operationTranscriptBudget(standalone.fsys(), standalone.inventory)
	if err != nil {
		t.Fatal(err)
	}
	second, err := operationTranscriptBudget(standalone.fsys(), standalone.inventory)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("N802: a standalone store recreated its transcript ledger between reads")
	}
}
