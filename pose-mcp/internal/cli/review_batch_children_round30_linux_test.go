//go:build linux

package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Batch round 30, Kill5: a descendant is killed only while it is the life
// the snapshot read, and its group only when every member is owned.
func TestOnlyOwnedProcessesAreKilled(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "bg.pid")
	// The leader and a background member share one new group; only the
	// background member is owned.
	leader := exec.Command("setsid", "sh", "-c", `sleep 30 & echo $! > "$0"; exec sleep 30`, pidFile)
	if err := leader.Start(); err != nil {
		t.Skip("setsid is not available:", err)
	}
	defer leader.Process.Kill()
	var bg int
	for i := 0; i < 100 && bg == 0; i++ {
		raw, _ := os.ReadFile(pidFile)
		bg, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
		time.Sleep(20 * time.Millisecond)
	}
	if bg == 0 {
		t.Fatal("the fixture's member did not start")
	}
	defer syscall.Kill(bg, syscall.SIGKILL)
	// Another life is not killed.
	killOwnedProcess(bg, "1", map[int]bool{bg: true})
	if !processAlive(bg, "") {
		t.Fatal("Kill5: a process whose start time differs was killed")
	}
	killOwnedProcess(bg, processStartTime(bg), map[int]bool{bg: true})
	deadline := time.Now().Add(2 * time.Second)
	for processAlive(bg, "") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if processAlive(bg, "") {
		t.Fatal("Kill5: the owned member survived")
	}
	if !processAlive(leader.Process.Pid, "") {
		t.Fatal("Kill5: the unowned leader of the shared group was killed")
	}
}

// Batch round 30, Registry5 and Finish5: a child record that cannot be read
// is no proof its child ended, and finish changes nothing while a recorded
// child runs.
func TestFinishWaitsForRecordedChildren(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	dir, err := batchChildrenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(dir, 0o755)
	bad := filepath.Join(dir, "12345.json")
	os.WriteFile(bad, []byte("{"), 0o644)
	if _, err := liveBatchChildren(root); err == nil {
		t.Fatal("Registry5: an unreadable record was taken for an ended child")
	}
	if _, err := os.Stat(bad); err != nil {
		t.Fatal("Registry5: the unreadable record was deleted")
	}
	os.Remove(bad)
	child := exec.Command("sleep", "30")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer child.Process.Kill()
	if _, err := writeBatchChildRecord(dir, child.Process.Pid); err != nil {
		t.Fatal(err)
	}
	if err := saveBatch(root, &reviewBatch{Schema: reviewBatchSchema, ID: "b1", State: "open"}); err != nil {
		t.Fatal(err)
	}
	if _, err := finishReviewBatch(root, true); err == nil || !strings.Contains(err.Error(), "still running") {
		t.Fatalf("Finish5: finish --abandon went on beside a live child: %v", err)
	}
}
