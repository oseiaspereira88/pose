package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func carryCacheGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "HOME="+t.TempDir())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// A whole, clean run is kept under its head; a later head seeds the results
// with the run of its nearest ancestor, never with one of another mode or of
// a head that is not an ancestor (spec
// pose-review-batch-prepare-reuses-and-parallelizes R1).
func TestAKeptValidationSeedsTheCarryOfADescendant(t *testing.T) {
	root := t.TempDir()
	carryCacheGit(t, root, "init", "-q", "-b", "main")
	commit := func(name string) string {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
		carryCacheGit(t, root, "add", name)
		carryCacheGit(t, root, "commit", "-q", "-m", name)
		return carryCacheGit(t, root, "rev-parse", "HEAD")
	}
	first := commit("a")
	keepValidationForCarry(root, validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, MatrixSHA256: "m", EngineVersion: "e", GeneratedAt: "2026-12-13T00:00:00Z", Checks: []checkResult{{ID: "m/s/c"}}, Mode: "strict", GitHead: first, Outcome: "pass"})
	second := commit("b")
	keepValidationForCarry(root, validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, MatrixSHA256: "m", EngineVersion: "e", GeneratedAt: "2026-12-13T00:00:00Z", Checks: []checkResult{{ID: "m/s/c"}}, Mode: "strict", GitHead: second, Outcome: "pass"})
	keepValidationForCarry(root, validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, MatrixSHA256: "m", EngineVersion: "e", GeneratedAt: "2026-12-13T00:00:00Z", Checks: []checkResult{{ID: "m/s/c"}}, Mode: "default", GitHead: second, Outcome: "pass"})
	// A run on a side branch is no ancestor of main.
	carryCacheGit(t, root, "checkout", "-q", "-b", "side", first)
	side := commit("c")
	keepValidationForCarry(root, validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, MatrixSHA256: "m", EngineVersion: "e", GeneratedAt: "2026-12-13T00:00:00Z", Checks: []checkResult{{ID: "m/s/c"}}, Mode: "strict", GitHead: side, Outcome: "pass"})
	carryCacheGit(t, root, "checkout", "-q", "main")
	commit("d")
	// A run at a head HEAD has not reached (moved back from) is no ancestor
	// either, though nothing of HEAD lies beyond it.
	ahead := commit("e")
	keepValidationForCarry(root, validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, MatrixSHA256: "m", EngineVersion: "e", GeneratedAt: "2026-12-13T00:00:00Z", Checks: []checkResult{{ID: "m/s/c"}}, Mode: "strict", GitHead: ahead, Outcome: "pass"})
	carryCacheGit(t, root, "reset", "-q", "--hard", "HEAD~1")
	// The seed is published where the delivery policy records results.
	writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"results_path":".pose/results/v.json"}`+"\n")
	if got := seedValidationCarry(root, ".pose/results/v.json", "strict"); got != second {
		t.Fatalf("seeded %q, want the nearest ancestor %q", got, second)
	}
	raw, err := os.ReadFile(filepath.Join(root, ".pose/results/v.json"))
	if err != nil || !strings.Contains(string(raw), second) || !strings.Contains(string(raw), `"mode": "strict"`) {
		t.Fatalf("the seeded results are not the strict run of %s: %v %s", second, err, raw)
	}
	if got := seedValidationCarry(root, ".pose/results/w.json", "isolated"); got != "" {
		t.Fatalf("a mode without a kept run seeded %q", got)
	}
}

// The cache keeps only the newest runs.
func TestTheCarryCacheKeepsTheNewestRuns(t *testing.T) {
	root := t.TempDir()
	carryCacheGit(t, root, "init", "-q")
	for i := 0; i < validationCarryCacheKeep+3; i++ {
		keepValidationForCarry(root, validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, MatrixSHA256: "m", EngineVersion: "e", GeneratedAt: "2026-12-13T00:00:00Z", Checks: []checkResult{{ID: "m/s/c"}}, Mode: "strict", GitHead: fmt.Sprintf("%040x", i+1)})
	}
	dir, err := validationCarryCacheDir(root)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != validationCarryCacheKeep {
		t.Fatalf("the cache holds %d runs, want %d: %v", len(entries), validationCarryCacheKeep, err)
	}
	// A run whose head or mode could escape the directory is not kept.
	keepValidationForCarry(root, validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, MatrixSHA256: "m", EngineVersion: "e", GeneratedAt: "2026-12-13T00:00:00Z", Checks: []checkResult{{ID: "m/s/c"}}, Mode: "x/../../escaped", GitHead: fmt.Sprintf("%040x", 99)})
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escaped.json")); err == nil {
		t.Fatal("a mode naming a path wrote outside the cache")
	}
}
