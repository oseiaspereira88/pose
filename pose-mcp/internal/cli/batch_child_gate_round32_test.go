package cli

import (
	"os"
	"strconv"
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
		t.Setenv(batchChildGateEnv, strconv.Itoa(int(r.Fd())))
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
