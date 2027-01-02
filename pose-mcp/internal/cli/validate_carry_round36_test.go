package cli

import (
	valcap "github.com/harne8/pose-mcp/internal/validate"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func round36KeptRun(n int, generated string) validationRunResult {
	head := strings.Repeat(string(rune('0'+n)), 40)
	return validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, Mode: "strict", GitHead: head, Outcome: "pass",
		MatrixSHA256: "m", EngineVersion: "e", GeneratedAt: generated, Checks: []checkResult{{ID: "m/s/c", Outcome: "pass", Output: "ok"}}}
}

// Batch round 36, prepare N801: with every time tied, consecutive keeps
// evict by publication order: a run that started earlier but was kept
// ninth stays, and the first kept goes.
func TestConsecutivePrunesFollowThePublicationOrder(t *testing.T) {
	root := t.TempDir()
	carryCacheGit(t, root, "init", "-q", "-b", "main")
	dir, err := validationCheckout(root).CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	stamp := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	beforeCarryList = func() {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			os.Chtimes(filepath.Join(dir, e.Name()), stamp, stamp)
		}
	}
	defer func() { beforeCarryList = nil }()
	name := func(n int) string { return strings.Repeat(string(rune('0'+n)), 40) + "-strict.json" }
	// Runs 0..7 are kept in order; run 8 started first but is kept ninth;
	// run 9 is kept tenth.
	for n := 0; n < 8; n++ {
		keepForCarry(root, round36KeptRun(n, "2026-12-13T00:00:10Z"))
	}
	keepForCarry(root, round36KeptRun(8, "2026-12-13T00:00:00Z"))
	keepForCarry(root, round36KeptRun(9, "2026-12-13T00:00:10Z"))
	for _, gone := range []int{0, 1} {
		if _, err := os.Lstat(filepath.Join(dir, name(gone))); err == nil {
			t.Fatalf("N801: run %d, kept among the first, survived", gone)
		}
	}
	for n := 2; n < 10; n++ {
		if _, err := os.Lstat(filepath.Join(dir, name(n))); err != nil {
			t.Fatalf("N801: run %d, among the last eight kept, was evicted: %v", n, err)
		}
	}
}

// Batch round 36, prepare N808 and N807: the cache keeps no check's output,
// in a file only its owner reads, and a run too large for the reader is
// not kept.
func TestTheCarryCacheKeepsNoOutput(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	carryCacheGit(t, root, "init", "-q", "-b", "main")
	run := round36KeptRun(0, "2026-12-13T00:00:00Z")
	run.Checks[0].Output = "INHERITED_SECRET_MARKER"
	keepForCarry(root, run)
	dir, err := validationCheckout(root).CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, run.GitHead+"-strict.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "INHERITED_SECRET_MARKER") {
		t.Fatal("N808: a check's output entered the cache")
	}
	// Windows reports only 0666 or 0444 for a regular file: access there is
	// its ACLs', not a mode (batch round 37, prepare N908).
	if info, _ := os.Stat(path); runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("N808: the cache entry is readable by others: %v", info.Mode())
	}
	big := round36KeptRun(1, "2026-12-13T00:00:00Z")
	big.Checks = nil
	for i := 0; len(big.Checks) < valcap.CacheMaxBytes/(4<<10)+1; i++ {
		big.Checks = append(big.Checks, checkResult{ID: strings.Repeat("c", 4<<10), Outcome: "pass"})
	}
	keepForCarry(root, big)
	if _, err := os.Lstat(filepath.Join(dir, big.GitHead+"-strict.json")); err == nil {
		t.Fatal("N807: a run the reader refuses was kept")
	}
}

// Batch round 37, prepare N901: a nested project's keep does not reorder
// the root's entries: the root still evicts its oldest.
func TestANestedProjectKeepsItsOwnOrder(t *testing.T) {
	root := t.TempDir()
	carryCacheGit(t, root, "init", "-q", "-b", "main")
	sub := filepath.Join(root, "sub")
	os.MkdirAll(sub, 0o755)
	dir, err := validationCheckout(root).CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	stamp := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	beforeCarryList = func() {
		filepath.Walk(dir, func(p string, _ os.FileInfo, _ error) error { os.Chtimes(p, stamp, stamp); return nil })
	}
	defer func() { beforeCarryList = nil }()
	for n := 0; n < 8; n++ {
		keepForCarry(root, round36KeptRun(n, "2026-12-13T00:00:10Z"))
	}
	keepForCarry(sub, round36KeptRun(0, "2026-12-13T00:00:10Z"))
	keepForCarry(root, round36KeptRun(8, "2026-12-13T00:00:10Z"))
	name := func(n int) string { return strings.Repeat(string(rune('0'+n)), 40) + "-strict.json" }
	if _, err := os.Lstat(filepath.Join(dir, name(0))); err == nil {
		t.Fatal("N901: the root's oldest survived after a nested keep")
	}
	if _, err := os.Lstat(filepath.Join(dir, name(1))); err != nil {
		t.Fatalf("N901: the root evicted a newer entry: %v", err)
	}
}

// Batch round 37, prepare N902: a cache file an earlier engine kept with
// check output is read without it.
func TestALegacyCacheFileIsReadWithoutOutput(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	carryCacheGit(t, root, "init", "-q", "-b", "main")
	run := round36KeptRun(0, "2026-12-13T00:00:00Z")
	run.Checks[0].Output = "LEGACY_SECRET_MARKER"
	dir, err := validationCheckout(root).CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(dir, 0o755)
	raw, _ := marshalValidationJSON(run)
	if err := os.WriteFile(filepath.Join(dir, run.GitHead+"-strict.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	cache, err := validationCheckout(root).OpenCache(false)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	got, ok := keptValidation(cache, run.GitHead, "strict")
	if !ok {
		t.Fatal("fixture: the legacy run was not read")
	}
	if b, _ := marshalValidationJSON(got); strings.Contains(string(b), "LEGACY_SECRET_MARKER") {
		t.Fatal("N902: a legacy cache file's output was read")
	}
}
