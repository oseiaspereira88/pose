package pose

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStorageResidueCheckpoint(t *testing.T) {
	root, s := terminalVerificationFixture(t, "2026-07-01", terminalVerificationPolicy)
	cp := CloseoutCheckpoint{SchemaVersion: 1, Scope: "spec:alpha", StartedAt: "2026-10-12T12:00:00Z", PlanDigest: "sha256:fixture", Completed: []string{"context"}}
	before, err := s.PlanCloseout(cp.Scope)
	if err != nil || !before.Terminal {
		t.Fatal(err, before.Terminal)
	}
	if err := s.WriteCloseoutCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	if got := s.ClassifyCloseoutCheckpoint(cp.Scope); got != "terminal" {
		t.Fatal(got)
	}
	if err := s.withGovernanceWriteGuard("test", func(Store) error {
		if got := s.ClassifyCloseoutCheckpoint(cp.Scope); got != "in-use" {
			t.Errorf("active: %s", got)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	second := cp
	second.StartedAt = "2026-10-23T12:00:00Z"
	if err := s.WriteCloseoutCheckpoint(second); err != nil {
		t.Fatal(err)
	}
	if s.ClearOwnedCloseoutCheckpoint(cp) == nil || !sameCheckpoint(s.InspectCloseoutCheckpoint(cp.Scope), second) {
		t.Fatal("cleared another operation")
	}
	for range 2 {
		if err := s.ClearOwnedCloseoutCheckpoint(second); err != nil {
			t.Fatal(err)
		}
	}
	after, err := s.PlanCloseout(cp.Scope)
	if err != nil || !after.Terminal || before.Digest != after.Digest {
		t.Fatal("checkpoint changed verdict", err)
	}
	writeReviewFixture(t, root, ".pose/specs/alpha.md", "---\nslug: alpha\nstatus: in-progress\ncreated_at: 2026-07-01\n---\n")
	if err := s.WriteCloseoutCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	if got := s.ClassifyCloseoutCheckpoint(cp.Scope); got != "resumable" {
		t.Fatal(got)
	}
	if s.ClearOwnedCloseoutCheckpoint(cp) == nil {
		t.Fatal("cleared resumable checkpoint")
	}
	cp.OutputDigests = map[string]string{".pose/specs/alpha.md": "wrong"}
	if err := s.WriteCloseoutCheckpoint(cp); err != nil {
		t.Fatal(err)
	}
	if s.ClassifyCloseoutCheckpoint(cp.Scope) != "invalid" || s.ClearOwnedCloseoutCheckpoint(cp) == nil {
		t.Fatal("ignored changed reference")
	}
	path := closeoutCheckpointPath(root, cp.Scope)
	saved := filepath.Join(t.TempDir(), "saved")
	if err := os.Rename(path, saved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(saved, path); err != nil {
		t.Fatal(err)
	}
	if s.ClearOwnedCloseoutCheckpoint(cp) == nil || s.InspectCloseoutCheckpoint(cp.Scope).State != CheckpointCorrupt {
		t.Fatal("accepted a symlink")
	}
}
