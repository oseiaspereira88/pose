package pose

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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
	if err := export.ExportDiagnostic(root, target, data); err != nil {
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
	if err := releasePublish(FilesOrNative(s.FS), &r, "manifest", filepath.Join(root, "release"), nil, raw); err == nil || len(r.Unconfirmed) != 1 || len(r.Effects) != 0 {
		t.Fatal(r, err)
	}
	if string(raw) != "original" {
		t.Fatal("producer lost original")
	}
}

func TestStorageLegacyValidationContract(t *testing.T) {
	root := t.TempDir()
	runStateTestGit(t, root, "init", "-q")
	raw := `{"schema_version":1,"generated_at":"2026-10-12T16:01:00Z","mode":"strict","checks":[{"id":"m/go/build","severity":"required","outcome":"pass"}]}`
	storageFixture(t, root, "results/report.json", raw)
	storageFixture(t, root, "results/current.json", raw)
	storageFixture(t, root, "policy/delivery.json", `{"schema_version":1,"results_path":".pose/results/current.json"}`)
	storageFixture(t, root, "results/duplicate.json", `{"schema_version":1,`+raw[1:])
	storageFixture(t, root, "results/aux.json", `{"schema_version":1,"checks":[]}`)
	storageFixture(t, root, "results/unknown.json", strings.Replace(raw, "pass", "unknown", 1))
	storageFixture(t, root, "results/large.json", raw+strings.Repeat(" ", 1<<20))
	runStateTestGit(t, root, "add", ".pose")
	runStateTestGit(t, root, "commit", "-qm", "samples")
	r, err := InventoryStorage(t.Context(), root, StorageOptions{})
	if err != nil || !r.Complete || r.ProtectedOutputs["legacy-validation-reports"].Files != 1 || r.ProtectedOutputs["declared-results-path"].Files != 1 || r.ProtectedOutputs["unresolved-results-and-auxiliaries"].Files != 4 {
		t.Fatal(err, r.ProtectedOutputs, r.Issues)
	}
}

func TestStorageConclusionReplacement(t *testing.T) {
	root := t.TempDir()
	record := ReviewConclusion{SchemaVersion: 1, RunID: "rrn-0123456789abcdef", State: ReviewConclusionRefused, Reasons: []string{"not ready"}}
	s := Store{Root: root, FS: replacedProofFiles{NativeFiles()}}
	got, err := publishReviewConclusion(s.Root, FilesOrNative(s.FS), Evidence(s).reviewConclusionRel, Conclusions(s).ReadReviewConclusion, record, true, nil)
	if !errors.Is(err, ErrPublishUnsynced) || got.Replayed {
		t.Fatal(got, err)
	}
}

func TestStorageLegacyResultRecheck(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	raw := `{"schema_version":1,"generated_at":"2026-10-12T16:01:00Z","mode":"strict","checks":[{"id":"m/go/build","severity":"required","outcome":"pass"}]}`
	p := storageFixture(t, root, "results/old.json", raw)
	dir, err := OpenInstanceDir(root, storageRoot, false)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	s := storageScan{report: StorageReport{Layout: 1, Complete: true}, files: map[string]storageFile{}, ids: map[string]bool{}}
	s.walk(t.Context(), dir, storageRoot, 0)
	if s.files[".pose/results/old.json"].result == nil {
		t.Fatal("legacy contract not observed")
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(raw, "pass", "fail", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	s.checking = true
	s.walk(t.Context(), dir, storageRoot, 0)
	if s.report.Complete || len(s.report.Issues) != 1 || s.report.Issues[0].Code != "concurrent-change" {
		t.Fatal(s.report.Issues)
	}
}

func TestStorageLegacyReviewCheck(t *testing.T) {
	t.Parallel()
	digest := "sha256:" + strings.Repeat("a", 64)
	attempt := ReviewAttempt{SchemaVersion: 1, ReviewID: "rva-0123456789abcdef", ReviewedAt: "2026-10-15T13:37:26Z", Scope: "spec:a", ScopeDigest: digest, PlanDigest: digest, Profile: "spec-closeout@1", Decision: "approved"}
	report := ReviewEvaluation{Scope: attempt.Scope, ScopeDigest: digest, PlanDigest: digest, Profile: attempt.Profile, Current: &attempt, BundleID: "rvb-" + strings.Repeat("a", 16), BundleDigest: digest}
	raw := string(CanonicalJSON(report))
	if legacyResultGroup([]byte(raw), "a.json") != "legacy-review-checks" {
		t.Fatal(raw)
	}
	for _, bad := range []string{
		strings.Replace(raw, "spec:a", "spec:b", 1),
		strings.Replace(raw, "rvb-a", "rvb-b", 1),
		strings.Replace(raw, `"fresh": false`, `"fresh": null`, 1),
		`{"fresh":false,` + raw[1:],
		`{"unexpected":true,` + raw[1:],
	} {
		if legacyResultGroup([]byte(bad), "a.json") != "" {
			t.Fatal("ambiguous review labelled", bad)
		}
	}
}
