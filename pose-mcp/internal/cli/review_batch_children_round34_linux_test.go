//go:build linux

package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/testgit"
)

// Batch round 34, runs N1: a child whose record cannot be rewritten to
// hold its descendants is not killed: it is left asked to stop, its record
// standing, and the stop names it.
func TestAChildThatCannotBeHeldIsNotKilled(t *testing.T) {
	testgit.SkipUnlessModesBind(t)
	dir := t.TempDir()
	stubborn := exec.Command("sh", "-c", `trap '' TERM; while :; do sleep 0.05; done`)
	registry := &batchChildRegistry{cmds: map[*exec.Cmd]chan struct{}{}, dir: filepath.Join(dir, "children")}
	defer func(old time.Duration) { batchChildGrace = old }(batchChildGrace)
	batchChildGrace = 200 * time.Millisecond
	if err := registry.start(stubborn); err != nil {
		t.Fatal(err)
	}
	defer stubborn.Process.Kill()
	go func() { _ = stubborn.Wait(); registry.done(stubborn) }()
	record := filepath.Join(registry.dir, strconv.Itoa(stubborn.Process.Pid)+".json")
	if err := os.Chmod(record, 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(registry.dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(registry.dir, 0o755) })
	time.Sleep(100 * time.Millisecond)
	registry.stopAll()
	if !processAlive(stubborn.Process.Pid, "") {
		t.Fatal("N1: a child without a durable hold was killed")
	}
	if !slices.Contains(registry.unheldChildren(), stubborn.Process.Pid) {
		t.Fatalf("N1: the stop does not name the unheld child: %v", registry.unheldChildren())
	}
	if _, err := os.Stat(record); err != nil {
		t.Fatalf("N1: the unheld child's record went: %v", err)
	}
	// Batch round 35, Stop10: the pass is released from waiting for the
	// child it left running.
	select {
	case <-registry.abandonedChannel():
	default:
		t.Fatal("Stop10: the pass still waits for a child the stop left running")
	}
}

// Batch round 34, runs N5: a child seen exited, not yet reaped, is not
// signalled by a stop: its PID and group are what a reap would free for
// reuse.
func TestAStopSignalsNoExitedChild(t *testing.T) {
	sleeper := exec.Command("sleep", "30")
	registry := &batchChildRegistry{cmds: map[*exec.Cmd]chan struct{}{}}
	defer func(old time.Duration) { batchChildGrace = old }(batchChildGrace)
	batchChildGrace = 100 * time.Millisecond
	if err := registry.start(sleeper); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sleeper.Process.Kill(); _ = sleeper.Wait() }()
	// The registry takes the child for exited and unreaped: it stands in
	// for a reused PID, which no stop may signal.
	registry.reap.Lock()
	registry.exited = map[*exec.Cmd]bool{sleeper: true}
	registry.reap.Unlock()
	go func() { time.Sleep(400 * time.Millisecond); registry.done(sleeper) }()
	registry.stopAll()
	if !processAlive(sleeper.Process.Pid, "") {
		t.Fatal("N5: a stop signalled a child already seen exited")
	}
}

// Runs N5: the registry's wait reaps a child once and reports its end.
func TestTheRegistryWaitReapsTheChild(t *testing.T) {
	t.Parallel()
	registry := &batchChildRegistry{cmds: map[*exec.Cmd]chan struct{}{}}
	cmd := exec.Command("sh", "-c", "exit 3")
	if err := registry.start(cmd); err != nil {
		t.Fatal(err)
	}
	err := registry.wait(cmd)
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 3 {
		t.Fatalf("N5: the wait reported %v", err)
	}
	if len(registry.cmds) != 0 || len(registry.exited) != 0 {
		t.Fatalf("N5: the ended child stayed registered: %v %v", registry.cmds, registry.exited)
	}
}
