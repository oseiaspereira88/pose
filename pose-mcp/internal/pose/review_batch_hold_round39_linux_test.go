package pose

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

// round39Hold starts a process, writes an earlier life's record for its
// PID, and holds it.
func round39Hold(t *testing.T, earlier batchHoldRecord, cleaned bool, shim bool) (string, *exec.Cmd, func(), error) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(BatchChildrenDirEnv, dir)
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	pid := cmd.Process.Pid
	earlier.PID = pid
	raw, _ := json.Marshal(earlier)
	if err := os.WriteFile(filepath.Join(dir, strconv.Itoa(pid)+".json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if cleaned {
		os.WriteFile(filepath.Join(dir, BatchShimCleanedName(pid)), []byte("cleaned start="+earlier.Start+"\n"), 0o644)
	}
	release, err := holdBatchReviewProcess(cmd, shim)
	return dir, cmd, release, err
}

// Batch round 39, runs N141: a reused PID never replaces the hold of an
// earlier shim that still lacks its cleanup confirmation, and a release
// removes only its own life's record and confirmation.
func TestAHoldNeverReplacesAnUnresolvedEarlierLife(t *testing.T) {
	dir, cmd, _, err := round39Hold(t, batchHoldRecord{Start: "earlier", Shim: true}, false, true)
	record := filepath.Join(dir, strconv.Itoa(cmd.Process.Pid)+".json")
	if err == nil || batchHoldStart(record) != "earlier" {
		t.Fatalf("N141: an unresolved earlier shim's hold was replaced: %v", err)
	}

	dir, cmd, _, err = round39Hold(t, batchHoldRecord{Start: "earlier", Shim: true}, true, true)
	record = filepath.Join(dir, strconv.Itoa(cmd.Process.Pid)+".json")
	if err != nil || batchHoldStart(record) != batchProcessStart(cmd.Process.Pid) {
		t.Fatalf("N141: a confirmed earlier shim kept its hold: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, BatchShimCleanedName(cmd.Process.Pid))); !os.IsNotExist(err) {
		t.Fatal("N141: the earlier life's confirmation outlived its record")
	}

	dir, cmd, _, err = round39Hold(t, batchHoldRecord{Start: "earlier"}, false, false)
	record = filepath.Join(dir, strconv.Itoa(cmd.Process.Pid)+".json")
	if err != nil || batchHoldStart(record) != batchProcessStart(cmd.Process.Pid) {
		t.Fatalf("N141: an ended adapter's hold was kept: %v", err)
	}

	// A record with no start cannot be told from this life.
	if _, _, _, err = round39Hold(t, batchHoldRecord{}, false, false); err == nil {
		t.Fatal("N141: a record of no known life was replaced")
	}
}

// Batch round 39, runs N141: the release of a hold leaves another life's
// record and confirmation.
func TestAReleaseRemovesOnlyItsOwnLife(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(BatchChildrenDirEnv, dir)
	cmd := exec.Command("true")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	release, err := holdBatchReviewProcess(cmd, false)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Wait()
	record := filepath.Join(dir, strconv.Itoa(pid)+".json")
	raw, _ := json.Marshal(batchHoldRecord{PID: pid, Start: "later", Shim: true})
	os.WriteFile(record, raw, 0o644)
	cleaned := filepath.Join(dir, BatchShimCleanedName(pid))
	os.WriteFile(cleaned, []byte("cleaned start=later\n"), 0o644)
	release()
	if batchHoldStart(record) != "later" {
		t.Fatal("N141: a release removed another life's record")
	}
	if _, err := os.Lstat(cleaned); err != nil {
		t.Fatal("N141: a release removed another life's confirmation")
	}
}
