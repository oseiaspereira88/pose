package pose

import "testing"

// Batch round 26, inventory N702: the scopes of one coordinator keep their
// operation values, a transcript's admission and verdict among them, in the
// coordinator's memo, so a value two scopes need is computed once, and every
// scope draws from the coordinator's one allowance.
func TestScopesOfOneCoordinatorShareTheOperationMemo(t *testing.T) {
	root, _ := d7ProbeCoordinatorRoot(t)
	counts := countLedgerComputations(t)
	var budgets []*reviewInventoryBudget
	err := (Store{Root: root}).WithReviewInventory().WithReviewCoordinator(func(shared Store) error {
		for i := 0; i < 2; i++ {
			if err := shared.WithReviewScopeOperationView(func(scope Store) error {
				budgets = append(budgets, scope.reviewInventory())
				_, err := operationScopedValue(scope.fsys(), "n702-probe\x00transcript", func() int { return 1 })
				return err
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := counts()["n702-probe"]; n != 1 {
		t.Fatalf("N702: two scopes computed the same operation value %d times", n)
	}
	if len(budgets) != 2 || budgets[0] != budgets[1] {
		t.Fatal("N702: the scopes drew from different allowances")
	}
}
