//go:build linux

package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// Batch round 33, N2: a child being killed keeps its record, listing its
// descendants, after it ends: a later run sees the record while any of
// them runs, and the record goes only once they have ended.
func TestAKilledChildsRecordStandsWhileADescendantRuns(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	dir, err := batchChildrenDir(root)
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command("sleep", "30")
	descendant := exec.Command("sleep", "30")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	if err := descendant.Start(); err != nil {
		t.Fatal(err)
	}
	defer descendant.Process.Kill()
	r := &batchChildRegistry{cmds: map[*exec.Cmd]chan struct{}{child: make(chan struct{})}, dir: dir}
	if _, err := writeBatchChildRecord(dir, child.Process.Pid); err != nil {
		t.Fatal(err)
	}
	d := processHandle{pid: descendant.Process.Pid, start: processStartTime(descendant.Process.Pid)}
	if !r.holdForKill(child, []processHandle{d}) {
		t.Fatal("the record could not be held")
	}
	child.Process.Kill()
	child.Wait()
	r.done(child)
	live, err := liveBatchChildren(root)
	if err != nil || len(live) != 1 || live[0] != d.pid {
		t.Fatalf("N2: the killed child's record did not stand for its running descendant: %v %v", live, err)
	}
	descendant.Process.Kill()
	descendant.Wait()
	deadline := time.Now().Add(2 * time.Second)
	for processAlive(d.pid, d.start) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if live, err := liveBatchChildren(root); err != nil || len(live) != 0 {
		t.Fatalf("an ended descendant kept the record: %v %v", live, err)
	}
	if _, err := os.Stat(filepath.Join(dir, strconv.Itoa(child.Process.Pid)+".json")); err == nil {
		t.Fatal("the record of an ended child and descendants was kept")
	}
}
