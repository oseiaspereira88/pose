package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

// Batch round 36, runs Release11: a shim's hold is released only with its
// cleanup confirmed, and the confirmation goes with it.
func TestAHoldStaysWithoutTheShimsConfirmation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(BatchChildrenDirEnv, dir)
	cmd := exec.Command("true")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	release, err := holdBatchReviewProcess(cmd)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Wait()
	record := filepath.Join(dir, strconv.Itoa(cmd.Process.Pid)+".json")
	release()
	if _, err := os.Lstat(record); err != nil {
		t.Fatal("Release11: the hold went without the shim's confirmation")
	}
}
