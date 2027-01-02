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

// Batch round 33, N3: killing an owned process signals that process alone,
// through its pidfd: never its group by number, even when every member was
// owned at the scan, since the membership can change before the signal.
func TestAnOwnedProcessIsKilledAloneNotItsGroup(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "bg.pid")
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
	owned := map[int]bool{bg: true, leader.Process.Pid: true}
	killOwnedProcess(bg, processStartTime(bg), owned)
	deadline := time.Now().Add(2 * time.Second)
	for processAlive(bg, "") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if processAlive(bg, "") {
		t.Fatal("N3: the owned process survived")
	}
	if !processAlive(leader.Process.Pid, "") {
		t.Fatal("N3: the group was signalled by number")
	}
}
