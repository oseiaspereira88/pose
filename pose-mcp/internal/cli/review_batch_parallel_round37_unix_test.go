//go:build unix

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

// Batch round 37, runs Signal12: where the wait cannot leave the child
// unreaped, a stop signals the child through its handle only, never the
// numeric group a later process could reuse: a group member the child did
// not end is not signalled by the stop's polite step.
func TestAStopWithoutANoReapWaitSignalsTheHandleOnly(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "member")
	child := exec.Command("sh", "-c", `sh -c 'trap "" HUP; echo $$ > "$0"; exec sleep 30' "$0" & trap 'exit 0' TERM; while :; do sleep 0.05; done`, pidFile)
	registry := &batchChildRegistry{cmds: map[*exec.Cmd]chan struct{}{}}
	defer func(old func(int) bool) { batchWaitExitedNoReap = old }(batchWaitExitedNoReap)
	batchWaitExitedNoReap = func(int) bool { return false }
	defer func(old time.Duration) { batchChildGrace = old }(batchChildGrace)
	batchChildGrace = 2 * time.Second
	if err := registry.start(child); err != nil {
		t.Fatal(err)
	}
	go func() { _ = registry.wait(child) }()
	var member int
	for i := 0; i < 100 && member == 0; i++ {
		raw, _ := os.ReadFile(pidFile)
		member, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
		time.Sleep(20 * time.Millisecond)
	}
	if member == 0 {
		t.Fatal("fixture: the group member did not start")
	}
	defer syscall.Kill(member, syscall.SIGKILL)
	registry.stopAll()
	if err := syscall.Kill(member, 0); err != nil {
		t.Fatalf("Signal12: the stop signalled the numeric group: %v", err)
	}
}
