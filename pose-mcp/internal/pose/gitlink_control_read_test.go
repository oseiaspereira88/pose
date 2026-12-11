package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Batch round 27, GL15-InventoryFixture: a control file that grows between
// its stat and its read is charged by the bytes read, not the size seen.
func TestAControlFileIsChargedByTheBytesRead(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	saved := readControlFile
	t.Cleanup(func() { readControlFile = saved })
	readControlFile = func(string, int64) ([]byte, error) { return []byte(strings.Repeat("y", 64)), nil }
	budget := &gitlinkControlBudget{entries: 100, bytes: 32, deadline: time.Now().Add(time.Minute)}
	err := digestControlTree(path, "store/config", map[string]string{}, budget, 0)
	if err == nil || !strings.Contains(err.Error(), "exceed") {
		t.Fatalf("GL15-InventoryFixture: a file that grew past the budget during its read was admitted: %v", err)
	}
}
