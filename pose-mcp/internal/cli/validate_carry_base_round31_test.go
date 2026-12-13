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
	keepValidationForCarry(root, validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, Mode: "strict", GitHead: first, Outcome: "pass",
		MatrixSHA256: "m", EngineVersion: "e", GeneratedAt: "2026-12-13T00:00:00Z", Checks: []checkResult{{ID: "m/s/c"}}})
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

// Batch round 32, Distance4 and Base4: at a merge the parent outranks a
// grandparent on a shorter side, whatever the range's commit count, and a
// nearer kept run that is not whole gives way to the next whole one.
func TestTheSeedIsTheNearestWholeRunByParentPath(t *testing.T) {
	root := t.TempDir()
	carryCacheGit(t, root, "init", "-q", "-b", "main")
	commit := func(name string) string {
		os.WriteFile(filepath.Join(root, name), []byte(name), 0o644)
		carryCacheGit(t, root, "add", name)
		carryCacheGit(t, root, "commit", "-q", "-m", name)
		return carryCacheGit(t, root, "rev-parse", "HEAD")
	}
	whole := func(head string) validationRunResult {
		return validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, Mode: "strict", GitHead: head, Outcome: "pass",
			MatrixSHA256: "m", EngineVersion: "e", GeneratedAt: "2026-12-13T00:00:00Z", Checks: []checkResult{{ID: "m/s/c"}}}
	}
	// The side branch is long: its grandparent of the merge has the
	// smaller rev-list count, the main parent the shorter parent path.
	commit("base")
	carryCacheGit(t, root, "checkout", "-q", "-b", "side")
	for _, n := range []string{"s1", "s2", "s3", "s4"} {
		commit(n)
	}
	grand := commit("g")
	commit("s6")
	carryCacheGit(t, root, "checkout", "-q", "main")
	parent := commit("p")
	carryCacheGit(t, root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "merge", "-q", "--no-ff", "-m", "merge", "side")
	keepValidationForCarry(root, whole(grand))
	keepValidationForCarry(root, whole(parent))
	writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"results_path":".pose/results/v.json"}`+"\n")
	if got := seedValidationCarry(root, ".pose/results/v.json", "strict"); got != parent {
		t.Fatalf("Distance4: seeded %q, want the parent %q", got, parent)
	}
	partial := whole(parent)
	partial.MaterialClean = false
	keepValidationForCarry(root, partial)
	if got := seedValidationCarry(root, ".pose/results/v.json", "strict"); got != grand {
		t.Fatalf("Base4: seeded %q, want the whole grandparent %q", got, grand)
	}
	// Batch round 33, Whole5: a nearer object without the fields its
	// producer writes gives way too.
	bare := validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, Mode: "strict", GitHead: parent}
	keepValidationForCarry(root, bare)
	if got := seedValidationCarry(root, ".pose/results/v.json", "strict"); got != grand {
		t.Fatalf("Whole5: seeded %q, want the whole grandparent %q", got, grand)
	}
}
