//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Batch round 30, C11Read: the records a checkpoint names are read only as
// bounded regular files inside the project: a FIFO is never opened, and a
// checkpoint naming a path outside the record directories is corrupt.
func TestACheckpointNamesOnlyRecordsItCanRead(t *testing.T) {
	root := snapshotRepo(t, map[string]string{".pose/README": "x"})
	fifo := ".pose/review-attestations/rva-fedcba9876543210.json"
	if err := os.MkdirAll(filepath.Join(root, filepath.Dir(fifo)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(root, fifo), 0o600); err != nil {
		t.Skipf("no FIFO here: %v", err)
	}
	done := make(chan string, 1)
	go func() { done <- CloseoutAttestationDigest(root, fifo) }()
	select {
	case got := <-done:
		if got != "" {
			t.Fatalf("C11Read: a FIFO has a digest: %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("C11Read: reading a checkpoint-named FIFO blocked")
	}
	store := Store{Root: root}
	for _, cp := range []CloseoutCheckpoint{
		{AttestationDigests: map[string]string{"../outside.json": "sha256:00"}},
		{BundleDigests: map[string]string{".pose/specs/alpha.md": "sha256:00"}},
		{Attestations: []string{"/etc/passwd"}},
	} {
		cp.SchemaVersion, cp.Scope, cp.StartedAt, cp.PlanDigest = CloseoutCheckpointSchemaVersion, "spec:alpha", "2026-12-08T00:00:00Z", "sha256:00"
		if err := Checkpoints(store).WriteCloseoutCheckpoint(cp); err != nil {
			t.Fatal(err)
		}
		if read := Checkpoints(store).InspectCloseoutCheckpoint("spec:alpha"); read.State != CheckpointCorrupt {
			t.Fatalf("C11Read: a checkpoint naming %+v reads as %s", cp, read.State)
		}
	}
}
