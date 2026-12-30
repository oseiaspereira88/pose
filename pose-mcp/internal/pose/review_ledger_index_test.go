package pose

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
)

// Count requests above the view. Counting underlying file opens alone
// would miss repeated copies and parses of bytes held by the view.
type ledgerSelectionFiles struct {
	Files
	reads atomic.Int64
}

func (f *ledgerSelectionFiles) UnderlyingFiles() Files { return f.Files }
func (f *ledgerSelectionFiles) ReadFile(name string) ([]byte, error) {
	if filepath.Base(filepath.Dir(name)) == "review-attestations" {
		f.reads.Add(1)
	}
	return f.Files.ReadFile(name)
}

func selectionFixture(t *testing.T, n int) ProjectRead {
	t.Helper()
	root := t.TempDir()
	runStateTestGit(t, root, "init", "-q")
	for i := range n {
		storageFixture(t, root, fmt.Sprintf("review-attestations/rva-%016x.json", i), fmt.Sprintf(`{"bundle_id":"rvb-%016x"}`, i))
	}
	runStateTestGit(t, root, "add", ".pose")
	runStateTestGit(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "test")
	return ProjectRead{Root: root}
}

func TestLedgerSelectionDistinctFilters(t *testing.T) {
	for _, n := range []int{8, 32} {
		base := selectionFixture(t, n)
		for _, k := range []int{1, 8, 32} {
			s := ledgerOperation(t, base)
			files := &ledgerSelectionFiles{Files: FilesOrNative(s.FS)}
			s.FS = files
			var wg sync.WaitGroup
			for j := range k {
				wg.Go(func() {
					for range 2 {
						answer, err := ReviewArchiveFor(s).ReadReviewAttestations(fmt.Sprintf("rvb-%016x", 1000+j))
						if err != nil || len(answer.Attestations)+len(answer.Coverage.Losses) != 0 {
							t.Errorf("n=%d k=%d: %v", n, k, err)
						}
					}
				})
			}
			wg.Wait()
			if got := files.reads.Load(); got != int64(n) {
				t.Fatalf("n=%d k=%d: %d source requests", n, k, got)
			}
			// A matching but invalid payload must go through the canonical loader.
			if _, err := ReviewArchiveFor(s).ReadReviewAttestations("rvb-0000000000000000"); err == nil {
				t.Fatal("accepted header as proof")
			}
			view, _ := governanceReadViewFromFiles(FilesOrNative(s.FS))
			audit := view.operation.audit()
			if len(audit.ChangedPaths)+len(audit.UnknownProducers) != 0 {
				t.Fatalf("audit: %+v", audit)
			}
		}
	}
}

func TestLedgerSelectionCoverage(t *testing.T) {
	for _, keyed := range []bool{false, true} {
		var s ProjectRead
		var bundle ReviewBundle
		if keyed {
			s, bundle, _ = keyedFixture(t)
		} else {
			s, bundle, _ = retentionFixture(t)
		}
		for i, text := range []string{`{"bundle_id":"rvb-0000000000000000","bundle_id":"other"}`, `{}`, `{"bundle_id":"abc",`} {
			storageFixture(t, s.Root, fmt.Sprintf("review-attestations/bad-%d.json", i), text)
		}
		dir := filepath.Join(s.Root, ".pose", "review-attestations")
		if err := os.Symlink("bad-0.json", filepath.Join(dir, "link.json")); err != nil {
			t.Fatal(err)
		}
		scoped := ledgerOperation(t, s)
		for _, id := range []string{"other", bundle.BundleID, ""} {
			fresh, err := ReviewArchiveFor(s).ReadReviewAttestations(id)
			if err != nil || len(fresh.Coverage.Losses) != 4 {
				t.Fatal(id, err, fresh.Coverage)
			}
			got, err := ReviewArchiveFor(scoped).ReadReviewAttestations(id)
			if err != nil || !reflect.DeepEqual(got, fresh) {
				t.Fatal(id, err, "selection differs")
			}
			if id != "other" && len(got.Attestations) != 1 {
				t.Fatal("valid attestation lost")
			}
			got.Coverage.Losses[0].Detail = "mutated"
			if len(got.Attestations) > 0 {
				got.Attestations[0].BundleID = "mutated"
			}
			again, err := ReviewArchiveFor(scoped).ReadReviewAttestations(id)
			if err != nil || !reflect.DeepEqual(again, fresh) {
				t.Fatal("caller changed memo")
			}
		}
	}
}

func TestLedgerSelectionAuditAndIsolation(t *testing.T) {
	s := selectionFixture(t, 8)
	base, view := beginGovernanceReadView(s)
	counts := countLedgerComputations(t)
	for _, producer := range []string{"first", "second"} {
		scoped := view.bindProducer(base, producer)
		if _, err := ReviewArchiveFor(scoped).ReadReviewAttestations("absent"); err != nil {
			t.Fatal(err)
		}
	}
	if counts()["attestation-selection"] != 2 {
		t.Fatal("selection shared between producers")
	}
	storageFixture(t, s.Root, "review-attestations/new.json", "{}")
	audit := view.operation.audit()
	if !audit.ChangedProducers["first"] || !audit.ChangedProducers["second"] {
		t.Fatalf("append hidden: %+v", audit)
	}
	next := ledgerOperation(t, s)
	got, err := ReviewArchiveFor(next).ReadReviewAttestations("absent")
	if err != nil || len(got.Coverage.Losses) != 1 {
		t.Fatal("new operation reused old capture", err)
	}
	next.Root = t.TempDir()
	if _, err := ReviewArchiveFor(next).ReadReviewAttestations("absent"); err == nil {
		t.Fatal("reuse outside captured root")
	}
}

func TestLedgerSelectionBudget(t *testing.T) {
	s := selectionFixture(t, 2)
	dir := filepath.Join(s.Root, ".pose", "review-attestations")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, budget := range []ledgerSelectionBudget{{1, 1024, 1024}, {2, 48, 1024}, {2, 1024, 48}} {
		got, err := captureAttestationSelection(FilesOrNative(s.FS), dir, InstanceRel(s.Root, "review-attestations"), entries, budget)
		if !errors.Is(err, errLedgerSelectionLimit) || got.ids != nil || got.losses != nil {
			t.Fatal("retained incomplete selection", err)
		}
	}
	for i := range 2 {
		storageFixture(t, s.Root, fmt.Sprintf("evidence/spec/example/rvb-%016x/bundle.json", i), "{}")
	}
	s.capture.view = &reviewOperationView{maxRecords: 1, maxInputBytes: 1024, maxRetainedText: 1024}
	if result, err := Evidence(s).listKeyedEvidence(); !errors.Is(err, errLedgerSelectionLimit) || result.Bundles != nil {
		t.Fatal("partial keyed index", err)
	}
	b := selectionBudget(nil)
	if !b.take(10000, 128<<20, 8<<20) || b.take(1, 0, 0) {
		t.Fatal("collection ceiling changed")
	}
}

// Rebuilding the per-operation index must preserve even the raw bytes of
// witnesses which are not part of the selected answer.
func TestLedgerSelectionPreservesEvidence(t *testing.T) {
	for _, keyed := range []bool{false, true} {
		var s ProjectRead
		var bundle ReviewBundle
		if keyed {
			s, bundle, _ = keyedFixture(t)
		} else {
			s, bundle, _ = retentionFixture(t)
		}
		snapshot := func() map[string]string {
			files := map[string]string{}
			err := filepath.WalkDir(filepath.Join(s.Root, ".pose"), func(path string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() {
					return nil
				}
				if !d.Type().IsRegular() {
					return fmt.Errorf("unexpected fixture entry %q", path)
				}
				b, err := os.ReadFile(path)
				files[path] = string(b)
				return err
			})
			if err != nil || len(files) == 0 {
				t.Fatal("invalid fixture", err)
			}
			return files
		}
		before := snapshot()
		for range 2 {
			scoped := ledgerOperation(t, s)
			for range 2 {
				got, err := ReviewArchiveFor(scoped).ReadReviewAttestations(bundle.BundleID)
				if err != nil || len(got.Attestations) != 1 {
					t.Fatal("read attestation", err)
				}
			}
			if !reflect.DeepEqual(before, snapshot()) {
				t.Fatal("ledger selection changed evidence")
			}
		}
	}
}
