//go:build unix

package cli

import (
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestAStepGetsTheTerminationItsParentGot covers spec
// pose-operator-flow-gaps-of-2026-12-15 R3: a SIGTERM sent to the process
// running a step reaches the step, which runs its own handler and ends,
// instead of outliving its parent.
func TestAStepGetsTheTerminationItsParentGot(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ready := dir + "/ready"
	go func() {
		for i := 0; i < 200; i++ {
			if _, err := os.Stat(ready); err == nil {
				_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
	}()
	start := time.Now()
	code, out := publishRunner(dir, nil, "sh", "-c", `trap 'kill $!; echo terminated; exit 7' TERM; : > ready; sleep 20 & wait`)
	if code != 7 || !strings.Contains(out, "terminated") || time.Since(start) > 10*time.Second {
		t.Fatalf("R3: the step did not get the termination: %d %q after %s", code, out, time.Since(start))
	}
}
