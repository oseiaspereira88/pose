//go:build unix

package pose

import (
	"os"
	"syscall"
	"testing"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 20, S2-N01: a sink's state replaced by a FIFO is refused
// without waiting on it.
func TestASinkStateFIFOIsRefusedWithoutWaiting(t *testing.T) {
	dir := t.TempDir()
	sink := settingapi.ActivitySink{Name: "s", URL: "https://example.invalid/hook"}
	path := activityDeliveryStatePath(dir, sink)
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skip(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := readActivityDeliveryState(dir, sink)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("S2-N01: a FIFO was read as the sink state")
		}
	case <-time.After(5 * time.Second):
		if w, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
			w.Close()
		}
		t.Fatal("S2-N01: reading the sink state waited on a FIFO")
	}
}
