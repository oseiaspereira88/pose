//go:build unix

package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Batch round 27, N1: stopping a parallel pass tells each child to stop
// before killing its group, so a child that owns a review adapter in another
// process group ends it; a child that does not stop is killed after the grace.
func TestStoppingAPassLetsEachChildEndItsDescendants(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "cleaned")
	polite := exec.Command("sh", "-c", `trap 'echo done > "$0"; exit 0' TERM; while :; do sleep 0.05; done`, marker)
	stubborn := exec.Command("sh", "-c", `trap '' TERM; while :; do sleep 0.05; done`)
	registry := &batchChildRegistry{cmds: map[*exec.Cmd]chan struct{}{}}
	defer func(old time.Duration) { batchChildGrace = old }(batchChildGrace)
	batchChildGrace = 2 * time.Second
	for _, cmd := range []*exec.Cmd{polite, stubborn} {
		if err := registry.start(cmd); err != nil {
			t.Fatal(err)
		}
		go func(cmd *exec.Cmd) { _ = cmd.Wait(); registry.done(cmd) }(cmd)
	}
	time.Sleep(200 * time.Millisecond)
	started := time.Now()
	registry.stopAll()
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("N1: the child was killed before it could end its own descendants: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Fatalf("N1: a child that ignores the stop was not killed after the grace (%s)", elapsed)
	}
	if registry.start(exec.Command("true")) == nil {
		t.Fatal("a stopped pass started another child")
	}
}
