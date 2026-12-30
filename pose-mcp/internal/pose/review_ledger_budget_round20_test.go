package pose

import "testing"

// Batch round 20, ledger-read-budget N1/N2: an entrypoint that reads the
// ledger makes one allowance for the whole operation: the run scan, the
// continuation check and the receipts share it.
func TestALedgerEntrypointMakesOneAllowance(t *testing.T) {
	root := snapshotRepo(t, map[string]string{".pose/README": "x"})
	store := Store{Root: root}
	for name, read := range map[string]func(){
		"history":  func() { _, _ = ReviewRuns(store).ReviewRunHistoryFindings() },
		"ledger":   func() { _, _ = ReviewRuns(store).ReviewRunLedgerFindings("rvb-0123456789abcdef") },
		"insights": func() { _, _ = FlowFor(store).Insights("workflow", 30) },
	} {
		before := reviewInventoryBudgetsMade.Load()
		read()
		if made := reviewInventoryBudgetsMade.Load() - before; made != 1 {
			t.Errorf("N1: %s made %d allowances, want one for the operation", name, made)
		}
	}
}
