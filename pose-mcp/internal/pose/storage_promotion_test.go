package pose

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoragePromotion(t *testing.T) {
	root := t.TempDir()
	dir, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	data := []byte("original")
	target := filepath.Join(root, "result")
	proof := ValidationOutput(data, true)
	export := ValidationOutput(data, false)
	if err := export.ExportDiagnostic(target, data); err != nil {
		t.Fatal(err)
	}
	if _, err := export.PromoteValidation(NativeFiles(), dir, target, data); err == nil {
		t.Fatal("export became proof")
	}
	if _, err := proof.PromoteValidation(NativeFiles(), dir, target, []byte("modified")); err == nil {
		t.Fatal("changed bytes accepted")
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "original" {
		t.Fatal("lost original")
	}
	next := []byte("second")
	published, err := ValidationOutput(next, true).PromoteValidation(NativeFiles(), dir, target, next)
	if err != nil || !published.Complete || published.Digest != sha256Prefixed(next) {
		t.Fatal(published, err)
	}
}

func TestStorageProtectedOutputs(t *testing.T) {
	root := t.TempDir()
	runStateTestGit(t, root, "init", "-q")
	storageFixture(t, root, "policy/delivery.json", `{"schema_version":1,"results_path":".pose/results/current.json"}`)
	storageFixture(t, root, "results/current.json", "current")
	storageFixture(t, root, "results/reproduce.bin", "keep")
	storageFixture(t, root, "results/legacy.json", "keep")
	storageFixture(t, root, "investigations/one/2026-10-01-findings.md", "unlinked")
	runStateTestGit(t, root, "add", ".pose")
	runStateTestGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "history")
	r, err := InventoryStorage(t.Context(), root, StorageOptions{})
	if err != nil || !r.Complete || r.ProtectedOutputs["declared-results-path"].Files != 1 || r.ProtectedOutputs["unresolved-results-and-auxiliaries"].Files != 2 || r.ProtectedOutputs["investigation-originals"].Files != 1 || r.ProtectedUnique == nil || r.ProtectedUnique.Files != 5 {
		t.Fatal(err, r.ProtectedOutputs, r.Issues)
	}
}
