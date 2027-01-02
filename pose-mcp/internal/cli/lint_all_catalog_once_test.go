package cli

import (
	"sync/atomic"
	"testing"

	posepkg "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 26, N7-LintAllCost: lint-spec --all reads the worktree's test
// catalogue once per root; a single lint reads it on every call.
func TestLintAllReadsTheTestCatalogueOnce(t *testing.T) {
	var calls atomic.Int32
	orig := loadLintWorktreeTests
	t.Cleanup(func() { loadLintWorktreeTests = orig })
	loadLintWorktreeTests = func(string) (*posepkg.TestCatalog, error) {
		calls.Add(1)
		return nil, nil
	}
	end := beginLintCatalogMemo("/r")
	for range 3 {
		lintCatalogFor("/r").worktreeTests()
	}
	end()
	if calls.Load() != 1 {
		t.Fatalf("--all read the catalogue %d times", calls.Load())
	}
	lintCatalogFor("/r").worktreeTests()
	lintCatalogFor("/r").worktreeTests()
	if calls.Load() != 3 {
		t.Fatalf("single lints reused a catalogue: %d reads", calls.Load())
	}
}
