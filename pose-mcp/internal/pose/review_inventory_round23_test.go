package pose

import "testing"

// Batch round 23, Allowance4Lifecycle: a Store that escaped a finished
// operation does not carry its consumed allowance into the next read.
func TestARetiredOperationsAllowanceIsNotCarried(t *testing.T) {
	var escaped Store
	if err := (Store{Root: t.TempDir()}).WithReviewOperationView(func(st Store) { escaped = st }); err != nil {
		t.Fatal(err)
	}
	if escaped.inventory == nil {
		t.Fatal("the operation set no allowance")
	}
	next, err := escaped.prepareReviewOperationRead()
	if err != nil {
		t.Fatal(err)
	}
	if next.inventory != nil {
		t.Fatal("Allowance4Lifecycle: the retired operation's allowance was carried")
	}
}
