package pose

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Batch round 15, close-orders N1: an uncommitted attestation passes the
// close's clean-tree gate only when this scope's close recorded it as its own.
func TestOnlyTheClosesOwnAttestationPassesItsGate(t *testing.T) {
	root := snapshotRepo(t, map[string]string{".pose/README": "x"})
	rel := ".pose/review-attestations/rva-0123456789abcdef.json"
	if err := os.MkdirAll(filepath.Join(root, filepath.Dir(rel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, rel), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := Store{Root: root}
	head := snapshotTestGit(t, root, "rev-parse", "HEAD")
	dirty, err := store.ungeneratedChanges("alpha", head)
	if err != nil || !slices.Contains(dirty, rel) {
		t.Fatalf("an attestation outside history passed the gate: %v %v", dirty, err)
	}
	if err := store.WriteCloseoutCheckpoint(CloseoutCheckpoint{SchemaVersion: CloseoutCheckpointSchemaVersion, Scope: "spec:alpha", StartedAt: "2026-12-08T00:00:00Z", PlanDigest: "sha256:00", Attestations: []string{rel}}); err != nil {
		t.Fatal(err)
	}
	if read := store.InspectCloseoutCheckpoint("spec:alpha"); read.State != CheckpointValid {
		t.Fatalf("checkpoint: %+v", read)
	}
	dirty, err = store.ungeneratedChanges("alpha", head)
	if err != nil || slices.Contains(dirty, rel) {
		t.Fatalf("the close's own attestation was held: %v %v", dirty, err)
	}
	// Another scope's checkpoint does not admit it.
	dirty, err = store.ungeneratedChanges("beta", head)
	if err != nil || !slices.Contains(dirty, rel) {
		t.Fatalf("another scope's attestation passed the gate: %v %v", dirty, err)
	}
}
