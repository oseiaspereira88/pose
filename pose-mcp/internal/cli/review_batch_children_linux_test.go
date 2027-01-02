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

// Batch round 28, Round3Ownership: a child that ignores the stop is killed
// after the grace with every descendant it started, its adapter in another
// process group included, and that end is verified.
func TestAKilledChildTakesItsAdapterGroupWithIt(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "adapter.pid")
	stubborn := exec.Command("sh", "-c", `trap '' TERM; setsid sh -c 'trap "" TERM; echo $$ > "$0"; while :; do sleep 0.05; done' "$0" & while :; do sleep 0.05; done`, pidFile)
	registry := &batchChildRegistry{cmds: map[*exec.Cmd]chan struct{}{}, dir: filepath.Join(dir, "children")}
	defer func(old time.Duration) { batchChildGrace = old }(batchChildGrace)
	batchChildGrace = 300 * time.Millisecond
	if err := registry.start(stubborn); err != nil {
		t.Fatal(err)
	}
	go func() { _ = stubborn.Wait(); registry.done(stubborn) }()
	var adapter int
	for i := 0; i < 100 && adapter == 0; i++ {
		raw, _ := os.ReadFile(pidFile)
		adapter, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
		time.Sleep(20 * time.Millisecond)
	}
	if adapter == 0 {
		t.Fatal("the fixture's adapter did not start")
	}
	defer syscall.Kill(adapter, syscall.SIGKILL)
	registry.stopAll()
	if processAlive(adapter, "") {
		t.Fatalf("Round3Ownership: the adapter group of a killed child outlived it (pid %d)", adapter)
	}
	if entries, _ := os.ReadDir(registry.dir); len(entries) != 0 {
		t.Fatalf("Round3Ownership: an ended child kept its record: %v", entries)
	}
}

// Round3Ownership: a child a forced exit left running is recorded beside
// the batch lock; a later run sees it while it lives and forgets it once it
// ends.
func TestARecordedLiveChildIsSeenUntilItEnds(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	dir, err := batchChildrenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command("sleep", "30")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer child.Process.Kill()
	if _, err := writeBatchChildRecord(dir, child.Process.Pid); err != nil {
		t.Fatal(err)
	}
	if live, err := liveBatchChildren(root); err != nil || len(live) != 1 || live[0] != child.Process.Pid {
		t.Fatalf("Round3Ownership: a live child was not seen: %v %v", live, err)
	}
	_ = child.Process.Kill()
	_ = child.Wait()
	if live, err := liveBatchChildren(root); err != nil || len(live) != 0 {
		t.Fatalf("Round3Ownership: an ended child was still seen: %v %v", live, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("Round3Ownership: an ended child's record was kept: %v", entries)
	}
}

// Round3Ownership: a run that finds a live child of an earlier run refuses
// before it clears the groups under way or settles anything.
func TestARunRefusesOverAnEarlierRunsLiveChild(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	dir, err := batchChildrenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command("sleep", "30")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = child.Process.Kill(); _ = child.Wait() }()
	if _, err := writeBatchChildRecord(dir, child.Process.Pid); err != nil {
		t.Fatal(err)
	}
	code, _, out := runBatch(t, root, "run", "--agent", "approver")
	if code == 0 || !strings.Contains(out, "still running (pid "+strconv.Itoa(child.Process.Pid)) {
		t.Fatalf("Round3Ownership: the run went on over a live child: %d %s", code, out)
	}
}
