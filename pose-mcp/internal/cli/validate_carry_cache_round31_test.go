package cli

import (
	"fmt"
	valcap "github.com/harne8/pose-mcp/internal/validate"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Batch round 31, Root3: a run kept for a project at sub/ is not read for
// the repository's top at the same head and mode: its relative check ids
// name other files.
func TestAKeptRunIsBoundToTheProjectPath(t *testing.T) {
	t.Parallel()
	top := t.TempDir()
	carryCacheGit(t, top, "init", "-q", "-b", "main")
	sub := filepath.Join(top, "sub")
	os.MkdirAll(sub, 0o755)
	os.WriteFile(filepath.Join(sub, "f"), []byte("x"), 0o644)
	carryCacheGit(t, top, "add", "-A")
	carryCacheGit(t, top, "commit", "-q", "-m", "x")
	head := carryCacheGit(t, top, "rev-parse", "HEAD")
	keepForCarry(sub, validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, MatrixSHA256: "m", EngineVersion: "e", GeneratedAt: "2026-12-13T00:00:00Z", Checks: []checkResult{{ID: "m/s/c"}}, Mode: "strict", GitHead: head, Outcome: "pass"})
	cache, err := validationCheckout(sub).OpenCache(false)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := keptValidation(cache, head, "strict"); !ok {
		t.Fatal("fixture: the run kept for sub/ does not read back for sub/")
	}
	cache.Close()
	cache, err = validationCheckout(top).OpenCache(false)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	if _, ok := keptValidation(cache, head, "strict"); ok {
		t.Fatal("Root3: the run kept for sub/ was read for the repository's top")
	}
}

// Batch round 31, Dir3: a cache directory swapped for a link between its
// check and its opening is refused, though the opening follows the link.
func TestASwappedCacheDirectoryIsRefused(t *testing.T) {
	root := t.TempDir()
	carryCacheGit(t, root, "init", "-q")
	dir, err := validationCheckout(root).CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(dir, 0o755)
	elsewhere := t.TempDir()
	t.Cleanup(func() { valcap.BetweenCacheCheckAndOpen = nil })
	valcap.BetweenCacheCheckAndOpen = func() {
		valcap.BetweenCacheCheckAndOpen = nil
		if err := os.Rename(dir, dir+".orig"); err != nil {
			t.Error(err)
		}
		if err := os.Symlink(elsewhere, dir); err != nil {
			t.Error(err)
		}
	}
	if cache, err := validationCheckout(root).OpenCache(false); err == nil {
		cache.Close()
		t.Fatal("Dir3: the cache opened through a link swapped in after its check")
	}
}

// Batch round 31, Prune3: a keep that listed the oldest entry never removes
// the entry another keep republishes under that name meanwhile.
func TestAKeepNeverPrunesAnotherKeepsFreshEntry(t *testing.T) {
	root := t.TempDir()
	carryCacheGit(t, root, "init", "-q")
	dir, err := validationCheckout(root).CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	head := func(i int) string { return fmt.Sprintf("%040x", i) }
	for i := 1; i <= valcap.CacheKeep; i++ {
		keepForCarry(root, validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, MatrixSHA256: "m", EngineVersion: "e", GeneratedAt: "2026-12-13T00:00:00Z", Checks: []checkResult{{ID: "m/s/c"}}, Mode: "strict", GitHead: head(i)})
		at := time.Now().Add(-time.Duration(100-i) * time.Minute)
		os.Chtimes(filepath.Join(dir, head(i)+"-strict.json"), at, at)
	}
	oldest := filepath.Join(dir, head(1)+"-strict.json")
	done := make(chan struct{})
	t.Cleanup(func() { betweenCarryListAndPrune = nil })
	once := false
	betweenCarryListAndPrune = func() {
		if once {
			return
		}
		once = true
		go func() {
			keepForCarry(root, validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, MatrixSHA256: "m", EngineVersion: "e", GeneratedAt: "2026-12-13T00:00:00Z", Checks: []checkResult{{ID: "m/s/c"}}, Mode: "strict", GitHead: head(1)})
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(300 * time.Millisecond):
		}
	}
	keepForCarry(root, validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, MatrixSHA256: "m", EngineVersion: "e", GeneratedAt: "2026-12-13T00:00:00Z", Checks: []checkResult{{ID: "m/s/c"}}, Mode: "strict", GitHead: head(50)})
	<-done
	if _, err := os.Stat(oldest); err != nil {
		t.Fatalf("Prune3: the entry another keep republished was pruned: %v", err)
	}
}
