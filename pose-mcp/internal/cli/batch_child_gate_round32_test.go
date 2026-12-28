//go:build unix

package cli

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// Batch round 32, N2: a batch child starts only on its gate's byte; a gate
// closed without it means the pass never registered the child.
func TestABatchChildWaitsForItsRegistration(t *testing.T) {
	t.Parallel()
	gate := func(open bool) bool {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		// The gate closes the descriptor it is given, so it gets one of its
		// own: handing it r's would leave r to close that number again when
		// it is finalized, by then perhaps another file's (spec
		// pose-operator-flow-gaps-of-2026-12-15 R4).
		fd, err := syscall.Dup(int(r.Fd()))
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
		inv := fixtureInvocation(t.TempDir())
		inv.awaitRegistration = func() bool { return readBatchChildGate(strconv.Itoa(fd)) }
		if open {
			w.Write([]byte{1})
		}
		w.Close()
		return inv.registeredChild()
	}
	if !gate(true) {
		t.Fatal("N2: a registered child did not start")
	}
	if gate(false) {
		t.Fatal("N2: a child its pass never registered started")
	}
	if !fixtureInvocation(t.TempDir()).registeredChild() {
		t.Fatal("a command outside a batch waited for a gate")
	}
}

// Exercise the actual binary entry point. An invocation with a synthetic
// environment cannot claim an inherited descriptor on its own.
func TestNativeBatchChildRegistration(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		payload string
		code    int
	}{{"\x01", 0}, {"\x00", 1}, {"", 1}} {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.WriteString(tc.payload); err != nil {
			t.Fatal(err)
		}
		w.Close()
		cmd := exec.Command(poseBinary(t), "version")
		cmd.Dir = t.TempDir()
		cmd.Env = append(os.Environ(), batchChildGateEnv+"=3", "POSE_USAGE_SUPPRESS_CLI=1")
		cmd.ExtraFiles = []*os.File{r}
		out, err := cmd.CombinedOutput()
		r.Close()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.code || (tc.code == 0 && !strings.Contains(string(out), "pose ")) || (tc.code == 1 && !strings.Contains(string(out), "before registering")) {
			t.Fatalf("gate %q: %v %s", tc.payload, err, out)
		}
	}
}
