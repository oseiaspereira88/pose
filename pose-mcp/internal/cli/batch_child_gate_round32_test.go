//go:build unix

package cli

import (
	"os"
	"strconv"
	"syscall"
	"testing"
)

// Batch round 32, N2: a batch child starts only on its gate's byte; a gate
// closed without it means the pass never registered the child.
func TestABatchChildWaitsForItsRegistration(t *testing.T) {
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
		t.Setenv(batchChildGateEnv, strconv.Itoa(fd))
		if open {
			w.Write([]byte{1})
		}
		w.Close()
		return awaitBatchChildGate()
	}
	if !gate(true) {
		t.Fatal("N2: a registered child did not start")
	}
	if gate(false) {
		t.Fatal("N2: a child its pass never registered started")
	}
	os.Unsetenv(batchChildGateEnv)
	if !awaitBatchChildGate() {
		t.Fatal("a command outside a batch waited for a gate")
	}
}
