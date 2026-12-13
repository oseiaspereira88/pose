//go:build linux

package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Batch round 33, runs N1: the shim starts the adapter only after the
// dispatcher opened its gate, which it does once the run is registered
// with the batch; a gate closed unopened starts nothing.
func TestTheShimWaitsForItsRegistrationGate(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, open := range []bool{false, true} {
		marker := filepath.Join(t.TempDir(), "ran")
		gr, gw, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		devnull, _ := os.Open(os.DevNull)
		cmd := exec.Command(self, ReviewShimArg, "/bin/sh", "sh", "-c", `: > "$0"`, marker)
		cmd.Env = append(os.Environ(), ReviewShimGateEnv+"=4")
		cmd.ExtraFiles = []*os.File{devnull, gr}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		gr.Close()
		devnull.Close()
		if open {
			gw.Write([]byte{1})
		}
		gw.Close()
		err = cmd.Wait()
		_, ran := os.Stat(marker)
		if open && (err != nil || ran != nil) {
			t.Fatalf("an opened gate did not start the adapter: %v %v", err, ran)
		}
		if !open && ran == nil {
			t.Fatal("runs N1: the adapter started before its run was registered")
		}
	}
}
