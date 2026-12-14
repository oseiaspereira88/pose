package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// Batch round 39, runs N142: an ended dispatch's record that cannot be
// removed is an error, not a reason to list the directory again for ever.
func TestAnEndedRecordThatStaysIsAnError(t *testing.T) {
	root, dir := round38ChildrenDir(t)
	dead := round38Dead(t)
	raw, _ := json.Marshal(batchChildRecord{PID: dead, Start: "1"})
	if err := os.WriteFile(filepath.Join(dir, strconv.Itoa(dead)+".json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)
	done := make(chan error, 1)
	go func() {
		_, err := liveBatchChildren(root)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("N142: a record that could not be removed counted as removed")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("N142: the listing repeats for ever over a record it cannot remove")
	}
}
