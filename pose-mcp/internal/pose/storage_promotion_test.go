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

func TestStoragePromotionIndependentClone(t *testing.T) {
	root := t.TempDir()
	runStateTestGit(t, root, "init", "-q")
	storageFixture(t, root, "policy/delivery.json", `{"schema_version":1,"enabled":true,"results_path":".pose/results/current.json"}`)
	dir, err := OpenInstanceDir(root, ".pose/results", true)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	data := []byte("{\"fixture\":true}\n")
	target := filepath.Join(root, ".pose", "results", "current.json")
	proof, err := ValidationOutput(data, true).PromoteValidation(NativeFiles(), dir, target, data)
	if err != nil || !proof.Complete {
		t.Fatal("promotion failed", err)
	}
	runStateTestGit(t, root, "add", ".pose/policy/delivery.json", ".pose/results/current.json")
	runStateTestGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "fixture")
	clone := t.TempDir()
	runStateTestGit(t, root, "clone", "--no-local", "-q", root, clone)
	policy, err := LoadDeliveryPolicy(clone)
	if err != nil || policy.ResultsPath != ".pose/results/current.json" {
		t.Fatal("lost policy", err)
	}
	copyPath := filepath.Join(clone, filepath.FromSlash(policy.ResultsPath))
	source, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	copyInfo, err := os.Stat(copyPath)
	if err != nil || os.SameFile(source, copyInfo) {
		t.Fatal("expected independent copy", err)
	}
	got, err := os.ReadFile(copyPath)
	if err != nil || int64(len(got)) != proof.Size || sha256Prefixed(got) != proof.Digest {
		t.Fatal("clone lost proof bytes", err)
	}
}

func TestStorageRelocatedResult(t *testing.T) {
	root := t.TempDir()
	runStateTestGit(t, root, "init", "-q")
	storageFixture(t, root, "policy/delivery.json", `{"schema_version":1,"enabled":true,"results_path":".pose/results/old.json"}`)
	current := storageFixture(t, root, "results/new.json", "moved")
	storageFixture(t, root, "results/aux", "keep")
	runStateTestGit(t, root, "add", ".pose")
	runStateTestGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "fixture")
	s := Store{Root: root}
	if _, err := Evidence(s).RecordRelocation(".pose/results/old.json", ".pose/results/new.json", "layout-migration"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(current, []byte("refreshed"), 0600); err != nil {
		t.Fatal(err)
	}
	check := func(relocated, declared, unresolved int) {
		t.Helper()
		r, err := InventoryStorage(t.Context(), root, StorageOptions{})
		if err != nil || !r.Complete || r.ProtectedOutputs["relocated-results-path"].Files != relocated ||
			r.ProtectedOutputs["declared-results-path"].Files != declared ||
			r.ProtectedOutputs["unresolved-results-and-auxiliaries"].Files != unresolved {
			t.Fatal(err, r.ProtectedOutputs, r.Issues)
		}
	}
	check(1, 0, 1)
	storageFixture(t, root, "results/old.json", "restored")
	check(0, 1, 2)
}

type replacedProofFiles struct{ Files }

func (f replacedProofFiles) Publish(name string, data []byte, perm os.FileMode, class string, expect PublishExpectation) error {
	if err := f.Files.Publish(name, data, perm, class, expect); err != nil {
		return err
	}
	return os.WriteFile(name, []byte("changed!"), 0600)
}

func TestStorageProofReplacement(t *testing.T) {
	root := t.TempDir()
	files := replacedProofFiles{NativeFiles()}
	raw := []byte("original")
	if err := writeImmutableJSONIn(files, filepath.Join(root, "seal"), raw); err == nil {
		t.Fatal("seal accepted replacement")
	}
	s := Store{Root: root, FS: files}
	var r OperationResult
	if err := s.releasePublish(&r, "manifest", filepath.Join(root, "release"), nil, raw); err == nil || len(r.Unconfirmed) != 1 || len(r.Effects) != 0 {
		t.Fatal(r, err)
	}
	if string(raw) != "original" {
		t.Fatal("producer lost original")
	}
}
