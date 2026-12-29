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
	dirty, err := CloseoutPlans(store).ungeneratedChanges("alpha", head)
	if err != nil || !slices.Contains(dirty, rel) {
		t.Fatalf("an attestation outside history passed the gate: %v %v", dirty, err)
	}
	if err := Checkpoints(store).WriteCloseoutCheckpoint(CloseoutCheckpoint{SchemaVersion: CloseoutCheckpointSchemaVersion, Scope: "spec:alpha", StartedAt: "2026-12-08T00:00:00Z", PlanDigest: "sha256:00", Attestations: []string{rel}, AttestationDigests: map[string]string{rel: CloseoutAttestationDigest(root, rel)}}); err != nil {
		t.Fatal(err)
	}
	if read := Checkpoints(store).InspectCloseoutCheckpoint("spec:alpha"); read.State != CheckpointValid {
		t.Fatalf("checkpoint: %+v", read)
	}
	// Named with its bytes is still not enough: the record is no mechanical
	// attestation of a sealed bundle of the scope, so it is committed first
	// (batch round 28, Close9InputAuthority). The close's real mechanical
	// attestation passing is covered end to end by the close tests.
	dirty, err = CloseoutPlans(store).ungeneratedChanges("alpha", head)
	if err != nil || !slices.Contains(dirty, rel) {
		t.Fatalf("Close9InputAuthority: a checkpoint-named record that no mechanical attestation produced passed the gate: %v %v", dirty, err)
	}
	// Another scope's checkpoint does not admit it.
	dirty, err = CloseoutPlans(store).ungeneratedChanges("beta", head)
	if err != nil || !slices.Contains(dirty, rel) {
		t.Fatalf("another scope's attestation passed the gate: %v %v", dirty, err)
	}
}

// Batch round 20, close-orders N301: a checkpoint names an attestation by
// its path and its bytes; a record rewritten after the close wrote it, or
// one named without a digest, is not the close's own.
func TestACheckpointAdmitsOnlyTheBytesTheCloseWrote(t *testing.T) {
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
	write := func(digests map[string]string) {
		t.Helper()
		if err := Checkpoints(store).WriteCloseoutCheckpoint(CloseoutCheckpoint{SchemaVersion: CloseoutCheckpointSchemaVersion, Scope: "spec:alpha", StartedAt: "2026-12-08T00:00:00Z", PlanDigest: "sha256:00", Attestations: []string{rel}, AttestationDigests: digests}); err != nil {
			t.Fatal(err)
		}
	}
	write(nil)
	if dirty, err := CloseoutPlans(store).ungeneratedChanges("alpha", head); err != nil || !slices.Contains(dirty, rel) {
		t.Fatalf("N301: a path named without its bytes passed the gate: %v %v", dirty, err)
	}
	write(map[string]string{rel: CloseoutAttestationDigest(root, rel)})
	if err := os.WriteFile(filepath.Join(root, rel), []byte("{\"decision\":\"approved\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if dirty, err := CloseoutPlans(store).ungeneratedChanges("alpha", head); err != nil || !slices.Contains(dirty, rel) {
		t.Fatalf("N301: a record rewritten after the close passed the gate: %v %v", dirty, err)
	}
}

// Batch round 20: another scope's closeout checkpoint, left by a close that
// stopped, does not keep this scope's clean-tree gate from passing.
func TestAnotherScopesCheckpointDoesNotBlockTheGate(t *testing.T) {
	root := snapshotRepo(t, map[string]string{".pose/README": "x"})
	store := Store{Root: root}
	head := snapshotTestGit(t, root, "rev-parse", "HEAD")
	if err := Checkpoints(store).WriteCloseoutCheckpoint(CloseoutCheckpoint{SchemaVersion: CloseoutCheckpointSchemaVersion, Scope: "spec:beta", StartedAt: "2026-12-09T00:00:00Z", PlanDigest: "sha256:00"}); err != nil {
		t.Fatal(err)
	}
	if dirty, err := CloseoutPlans(store).ungeneratedChanges("alpha", head); err != nil || len(dirty) != 0 {
		t.Fatalf("another scope's checkpoint held the gate: %v %v", dirty, err)
	}
}

// Batch round 28, Close9BundleGate: a fresh bundle the close did not seal,
// another scope's or one a checkpoint names without a sealed record of this
// scope behind it, is a review input committed first, never an output.
func TestOnlyTheClosesOwnBundlePassesItsGate(t *testing.T) {
	root := snapshotRepo(t, map[string]string{".pose/README": "x"})
	rel := ".pose/review-bundles/rvb-0123456789abcdef.json"
	if err := os.MkdirAll(filepath.Join(root, filepath.Dir(rel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, rel), []byte(`{"bundle_id":"rvb-0123456789abcdef"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := Store{Root: root}
	head := snapshotTestGit(t, root, "rev-parse", "HEAD")
	if dirty, err := CloseoutPlans(store).ungeneratedChanges("alpha", head); err != nil || !slices.Contains(dirty, rel) {
		t.Fatalf("Close9BundleGate: a bundle no close sealed passed the gate: %v %v", dirty, err)
	}
	if err := Checkpoints(store).WriteCloseoutCheckpoint(CloseoutCheckpoint{SchemaVersion: CloseoutCheckpointSchemaVersion, Scope: "spec:alpha", StartedAt: "2026-12-11T00:00:00Z", PlanDigest: "sha256:00", BundleDigests: map[string]string{rel: CloseoutAttestationDigest(root, rel)}}); err != nil {
		t.Fatal(err)
	}
	if dirty, err := CloseoutPlans(store).ungeneratedChanges("alpha", head); err != nil || !slices.Contains(dirty, rel) {
		t.Fatalf("Close9BundleGate: a checkpoint-named record that is no sealed bundle of the scope passed the gate: %v %v", dirty, err)
	}
}
