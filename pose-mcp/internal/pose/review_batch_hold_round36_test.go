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
	release, err := holdBatchReviewProcess(cmd, true)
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

// Batch round 37, runs Darwin12: a direct adapter, with no shim to confirm
// anything, leaves no hold once it ended.
func TestADirectAdapterHoldGoesWhenItEnds(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(BatchChildrenDirEnv, dir)
	cmd := exec.Command("true")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	release, err := holdBatchReviewProcess(cmd, false)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Wait()
	release()
	if _, err := os.Lstat(filepath.Join(dir, strconv.Itoa(cmd.Process.Pid)+".json")); !os.IsNotExist(err) {
		t.Fatalf("Darwin12: a direct adapter's hold stayed: %v", err)
	}
}

// Batch round 37, runs Identity12: a confirmation with no start identity
// confirms nothing.
func TestAnEmptyStartConfirmsNothing(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, BatchShimCleanedName(4242)), []byte("cleaned start=\n"), 0o644)
	if BatchShimCleanedFor(dir, 4242, "") {
		t.Fatal("Identity12: an empty start confirmed a shim")
	}
}
