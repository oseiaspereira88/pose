package pose

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Batch round 23, GL11Inventory: the inventory charges the bytes it read and
// stops past its deadline.
func TestTheControlInventoryChargesWhatItReadsAndStopsInTime(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	budget := &gitlinkControlBudget{entries: 10, bytes: 100, deadline: time.Now().Add(time.Minute)}
	if err := digestControlTree(filepath.Join(dir, "config"), "s/config", map[string]string{}, budget, 0); err != nil || budget.bytes != 90 {
		t.Fatalf("the bytes read were not charged: %d %v", budget.bytes, err)
	}
	late := &gitlinkControlBudget{entries: 10, bytes: 100, deadline: time.Now().Add(-time.Second)}
	if err := digestControlTree(filepath.Join(dir, "config"), "s/config", map[string]string{}, late, 0); err == nil {
		t.Fatal("an inventory past its deadline went on")
	}
}
