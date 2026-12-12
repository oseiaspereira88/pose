package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// Batch round 31, Base3: a nearer kept run that does not read gives way to
// the next valid one, instead of an empty seed.
func TestAnUnreadableNearerRunGivesWayToTheNextOne(t *testing.T) {
	root := t.TempDir()
	carryCacheGit(t, root, "init", "-q", "-b", "main")
	commit := func(name string) string {
		os.WriteFile(filepath.Join(root, name), []byte(name), 0o644)
		carryCacheGit(t, root, "add", name)
		carryCacheGit(t, root, "commit", "-q", "-m", name)
		return carryCacheGit(t, root, "rev-parse", "HEAD")
	}
	first := commit("a")
	keepValidationForCarry(root, validationRunResult{Mode: "strict", GitHead: first, Outcome: "pass"})
	second := commit("b")
	dir, err := validationCarryCacheDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, second+"-strict.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	commit("c")
	writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"results_path":".pose/results/v.json"}`+"\n")
	if got := seedValidationCarry(root, ".pose/results/v.json", "strict"); got != first {
		t.Fatalf("Base3: seeded %q, want the next valid run %q", got, first)
	}
}
