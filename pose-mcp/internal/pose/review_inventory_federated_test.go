package pose

import "testing"

// Batch round 27, N807 and N802: the stores of one operation draw from one
// allowance whatever root they read, and a standalone store that took an
// allowance shares its transcript ledger across its reads.
func TestOneOperationHasOneAllowanceAcrossRoots(t *testing.T) {
	root, _ := d7ProbeCoordinatorRoot(t)
	other, _ := d7ProbeCoordinatorRoot(t)
	err := WithReviewCoordinator(ProjectRead{Root: root}, func(shared ProjectRead) error {
		federated := ProjectRead{Root: other, FS: shared.FS}
		if a, b := reviewInventory(FilesOrNative(shared.FS), shared.capture.inventory), reviewInventory(FilesOrNative(federated.FS), federated.capture.inventory); a != b {
			t.Error("N807: a federated root opened an allowance of its own")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	standalone := WithReviewInventory(ProjectRead{Root: root})
	first, err := operationTranscriptBudget(FilesOrNative(standalone.FS), standalone.capture.inventory)
	if err != nil {
		t.Fatal(err)
	}
	second, err := operationTranscriptBudget(FilesOrNative(standalone.FS), standalone.capture.inventory)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("N802: a standalone store recreated its transcript ledger between reads")
	}
}
