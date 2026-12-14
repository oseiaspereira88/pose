package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Batch round 37, runs Start12: a shim whose adapter could not start
// confirms that its run's processes ended, so the failed launch frees its
// slot for a retry.
func TestAShimWhoseAdapterCannotStartConfirmsTheEnd(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cmd := exec.Command(self, ReviewShimArg, filepath.Join(dir, "missing-adapter"), "missing-adapter")
	cmd.Env = append(os.Environ(), ReviewShimCleanupDirEnv+"="+dir)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	start := batchProcessStart(cmd.Process.Pid)
	err = cmd.Wait()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 127 {
		t.Fatalf("fixture: the shim did not fail the launch: %v", err)
	}
	if !BatchShimCleanedFor(dir, cmd.Process.Pid, start) {
		t.Fatal("Start12: a launch that started no adapter left no confirmation")
	}
}
