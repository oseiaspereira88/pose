package pose

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

// Batch round 32, runs N1: a dispatch run by a batch records its review
// process in the batch's children directory while it runs, and removes the
// record once it was waited for.
func TestABatchDispatchHoldsItsReviewProcess(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(BatchChildrenDirEnv, dir)
	cmd := exec.Command("sleep", "5")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	release := holdBatchReviewProcess(cmd)
	path := filepath.Join(dir, strconv.Itoa(cmd.Process.Pid)+".json")
	raw, err := os.ReadFile(path)
	var rec struct {
		PID int `json:"pid"`
	}
	if err != nil || json.Unmarshal(raw, &rec) != nil || rec.PID != cmd.Process.Pid {
		t.Fatalf("runs N1: the running review process is not recorded: %q %v", raw, err)
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	release()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the record outlived the process: %v", err)
	}
}
