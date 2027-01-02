package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// round38ChildrenDir is the batch children directory of a fresh repository.
func round38ChildrenDir(t *testing.T) (string, string) {
	root := committedRepo(t)
	dir, err := batchChildrenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(dir, 0o755)
	return root, dir
}

// round38Dead is the pid of a process that ended.
func round38Dead(t *testing.T) int {
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	return gone.Process.Pid
}

// Batch round 38, runs Legacy13: a dispatch record from an engine before
// the shim field still needs its shim's confirmation on Linux.
func TestALegacyDispatchRecordStillNeedsItsConfirmation(t *testing.T) {
	t.Parallel()
	root, dir := round38ChildrenDir(t)
	dead := round38Dead(t)
	os.WriteFile(filepath.Join(dir, strconv.Itoa(dead)+".json"), []byte(`{"pid":`+strconv.Itoa(dead)+`,"start":"1","parent":4242}`), 0o644)
	if _, err := liveBatchChildren(root); err == nil || !strings.Contains(err.Error(), "without confirming") {
		t.Fatalf("Legacy13: a legacy shim record was released unconfirmed: %v", err)
	}
}

// Batch round 38, runs Hold13: a survivor's existing record, even one whose
// start differs or cannot be read, is never replaced.
func TestASurvivorNeverReplacesAnUncertainHold(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	h := processHandle{pid: cmd.Process.Pid, start: processStartTime(cmd.Process.Pid)}
	path := filepath.Join(dir, strconv.Itoa(h.pid)+".json")
	raw, _ := json.Marshal(batchChildRecord{PID: h.pid, Parent: 7, Shim: boolRef(true)})
	os.WriteFile(path, raw, 0o644)
	r := &batchChildRegistry{dir: dir}
	if r.recordSurvivors([]processHandle{h}) {
		t.Fatal("fixture: the survivor was not alive")
	}
	got, _ := os.ReadFile(path)
	if string(got) != string(raw) {
		t.Fatalf("Hold13: a startless shim hold was replaced: %s", got)
	}
}

// Batch round 38, runs Tree13: where the wait cannot leave the child
// unreaped, the forced stop kills the child through its handle and
// signals none of its descendants.
func TestAForcedStopWithoutANoReapWaitSignalsNoDescendant(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "member")
	child := exec.Command("sh", "-c", `sh -c 'trap "" TERM HUP; echo $$ > "$0"; while :; do sleep 0.05; done' "$0" & trap '' TERM; while :; do sleep 0.05; done`, pidFile)
	registry := &batchChildRegistry{cmds: map[*exec.Cmd]chan struct{}{}}
	defer func(old func(int) bool) { batchWaitExitedNoReap = old }(batchWaitExitedNoReap)
	batchWaitExitedNoReap = func(int) bool { return false }
	defer func(old time.Duration) { batchChildGrace = old }(batchChildGrace)
	batchChildGrace = 500 * time.Millisecond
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
		t.Fatal("fixture: the descendant did not start")
	}
	defer syscall.Kill(member, syscall.SIGKILL)
	registry.stopAll()
	time.Sleep(100 * time.Millisecond)
	if err := syscall.Kill(member, 0); err != nil {
		t.Fatalf("Tree13: a descendant was signalled through an unstable pid: %v", err)
	}
}

// Batch round 38, runs Snapshot13: a hold published after the listing by a
// dispatch that then ended is found by a listing again.
func TestAHoldPublishedAfterTheListingIsFound(t *testing.T) {
	root, dir := round38ChildrenDir(t)
	dead := round38Dead(t)
	raw, _ := json.Marshal(batchChildRecord{PID: dead, Start: "1"})
	os.WriteFile(filepath.Join(dir, strconv.Itoa(dead)+".json"), raw, 0o644)
	shim := exec.Command("sleep", "30")
	if err := shim.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { shim.Process.Kill(); shim.Wait() }()
	once := false
	afterBatchChildrenListing = func() {
		if once {
			return
		}
		once = true
		raw, _ := json.Marshal(batchChildRecord{PID: shim.Process.Pid, Start: processStartTime(shim.Process.Pid), Parent: dead, Shim: boolRef(true)})
		os.WriteFile(filepath.Join(dir, strconv.Itoa(shim.Process.Pid)+".json"), raw, 0o644)
	}
	defer func() { afterBatchChildrenListing = nil }()
	live, err := liveBatchChildren(root)
	if err != nil || len(live) != 1 || live[0] != shim.Process.Pid {
		t.Fatalf("Snapshot13: a hold published after the listing was missed: %v %v", live, err)
	}
}
