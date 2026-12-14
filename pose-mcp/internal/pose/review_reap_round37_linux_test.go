package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Batch round 37, reclaims S1: a helper with a clean environment that
// still names the runtime in its arguments keeps it unproven ended.
func TestAHelperNamingTheRuntimeKeepsItUnprovenEnded(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, TerminationUnconfirmedFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if !runtimeProcessesProvenEnded(dir) {
		t.Fatal("fixture: an unused runtime was not proven ended")
	}
	helper := exec.Command("/bin/sh", "-c", "sleep 30; :", filepath.Join(dir, "out"))
	helper.Env = []string{}
	if err := helper.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { helper.Process.Kill(); helper.Wait() }()
	time.Sleep(100 * time.Millisecond)
	if runtimeProcessesProvenEnded(dir) {
		t.Fatal("S1: a helper naming the runtime in its arguments was taken as ended")
	}
	cwd := exec.Command("/bin/sleep", "30")
	cwd.Env, cwd.Dir = []string{}, dir
	helper.Process.Kill()
	helper.Wait()
	if err := cwd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cwd.Process.Kill(); cwd.Wait() }()
	time.Sleep(100 * time.Millisecond)
	if runtimeProcessesProvenEnded(dir) {
		t.Fatal("S1: a helper working in the runtime was taken as ended")
	}
}
