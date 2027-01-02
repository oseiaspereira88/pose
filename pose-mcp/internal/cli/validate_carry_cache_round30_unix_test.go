//go:build unix

package cli

import (
	valcap "github.com/harne8/pose-mcp/internal/validate"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// Batch round 30, N1, N3, N4 and N6: the carry cache reads only its own
// regular entries, bounded and naming their head and mode; prunes only its
// own files; and the seed never writes through a link nor outside the
// administrative records.
func TestTheCarryCacheAndSeedStayInTheirFiles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	carryCacheGit(t, root, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(root, "a"), []byte("a"), 0o644)
	carryCacheGit(t, root, "add", "a")
	carryCacheGit(t, root, "commit", "-q", "-m", "a")
	head := carryCacheGit(t, root, "rev-parse", "HEAD")
	writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"results_path":".pose/results/v.json"}`+"\n")
	dir, err := validationCheckout(root).CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(dir, 0o755)
	// N3: an abbreviated head names no entry, so nothing is sliced short.
	os.WriteFile(filepath.Join(dir, "HEAD-strict.json"), []byte(`{"git_head":"HEAD","mode":"strict"}`), 0o644)
	if got := seedValidationCarry(root, ".pose/results/v.json", "strict"); got != "" {
		t.Fatalf("N3: a short head seeded %q", got)
	}
	// N4: an entry that is a FIFO is not read (the read would block), and
	// one whose payload names another head is not seeded.
	fifo := filepath.Join(dir, head+"-strict.json")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := seedValidationCarry(root, ".pose/results/v.json", "strict"); got != "" {
		t.Fatalf("N4: a FIFO entry seeded %q", got)
	}
	os.Remove(fifo)
	os.WriteFile(fifo, []byte(`{"git_head":"`+strings.Repeat("0", 40)+`","mode":"strict"}`), 0o644)
	if got := seedValidationCarry(root, ".pose/results/v.json", "strict"); got != "" {
		t.Fatalf("N3: an entry naming another head seeded %q", got)
	}
	// N4: an unrelated JSON file in the cache directory is never pruned.
	foreign := filepath.Join(dir, "notes.json")
	os.WriteFile(foreign, []byte("{}"), 0o644)
	for i := 0; i < valcap.CacheKeep+2; i++ {
		keepForCarry(root, validationRunResult{Mode: "strict", GitHead: strings.Repeat("ab", 19) + string(rune('a'+i%6)) + string(rune('a'+i/6)), Outcome: "pass"})
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatalf("N4: pruning deleted a file the cache does not own: %v", err)
	}
	// N1: a results path that is a link to a file outside is replaced, not
	// written through.
	keepForCarry(root, validationRunResult{Mode: "strict", GitHead: head, Outcome: "pass"})
	outside := filepath.Join(t.TempDir(), "victim.json")
	os.WriteFile(outside, []byte("keep"), 0o644)
	os.MkdirAll(filepath.Join(root, ".pose/results"), 0o755)
	if err := os.Symlink(outside, filepath.Join(root, ".pose/results/v.json")); err != nil {
		t.Fatal(err)
	}
	seedValidationCarry(root, ".pose/results/v.json", "strict")
	if raw, _ := os.ReadFile(outside); string(raw) != "keep" {
		t.Fatalf("N1: the seed wrote through a link: %q", raw)
	}
	// N6: a results path outside the administrative records is not seeded.
	writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"results_path":"reports/checks.json"}`+"\n")
	if got := seedValidationCarry(root, "reports/checks.json", "strict"); got != "" {
		t.Fatalf("N6: a material results path was seeded at %q", got)
	}
}
