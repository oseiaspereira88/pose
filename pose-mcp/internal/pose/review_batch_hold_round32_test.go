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
	release, err := holdBatchReviewProcess(cmd, false)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, strconv.Itoa(cmd.Process.Pid)+".json")
	raw, err := os.ReadFile(path)
	var rec struct {
		PID int `json:"pid"`
	}
	if err != nil || json.Unmarshal(raw, &rec) != nil || rec.PID != cmd.Process.Pid {
		t.Fatalf("runs N1: the running review process is not recorded: %q %v", raw, err)
	}
	// The shim confirms its run's processes ended, as it does on a clean
	// end (batch round 36, runs Release11).
	start := batchProcessStart(cmd.Process.Pid)
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	cleaned := filepath.Join(dir, BatchShimCleanedName(cmd.Process.Pid))
	os.WriteFile(cleaned, []byte("cleaned start="+start+"\n"), 0o644)
	release()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the record outlived the process: %v", err)
	}
	if _, err := os.Stat(cleaned); !os.IsNotExist(err) {
		t.Fatalf("Reuse11: the confirmation outlived its registration: %v", err)
	}
}

// Batch round 33, runs N1: a run that cannot be registered with its batch
// is an error, not a silent no-op, so the dispatch never reviews unseen.
func TestARunThatCannotBeRegisteredIsRefused(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	t.Setenv(BatchChildrenDirEnv, dir)
	cmd := exec.Command("sleep", "5")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	if _, err := holdBatchReviewProcess(cmd, false); err == nil {
		t.Fatal("runs N1: an unwritable registration was reported as held")
	}
	t.Setenv(BatchChildrenDirEnv, "relative/dir")
	if _, err := holdBatchReviewProcess(cmd, false); err == nil {
		t.Fatal("runs N1: a relative registration directory was ignored")
	}
}
