package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Batch round 34, prepare N601: a nearer kept run that names a check twice,
// or one with no id, is no seed: the search goes on to the farther whole
// run instead of ending at a seed the carry then refuses.
func TestANearerRunWithARepeatedCheckGivesWay(t *testing.T) {
	for name, checks := range map[string][]checkResult{
		"repeated": {{ID: "m/s/c"}, {ID: "m/s/c"}},
		"empty":    {{ID: "m/s/c"}, {ID: " "}},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			carryCacheGit(t, root, "init", "-q", "-b", "main")
			commit := func(file string) string {
				os.WriteFile(filepath.Join(root, file), []byte(file), 0o644)
				carryCacheGit(t, root, "add", file)
				carryCacheGit(t, root, "commit", "-q", "-m", file)
				return carryCacheGit(t, root, "rev-parse", "HEAD")
			}
			run := func(head string, checks []checkResult) validationRunResult {
				return validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, Mode: "strict", GitHead: head, Outcome: "pass",
					MatrixSHA256: "m", EngineVersion: "e", GeneratedAt: "2026-12-13T00:00:00Z", Checks: checks}
			}
			first := commit("a")
			keepValidationForCarry(root, run(first, []checkResult{{ID: "m/s/c"}}))
			second := commit("b")
			keepValidationForCarry(root, run(second, checks))
			commit("c")
			writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"results_path":".pose/results/v.json"}`+"\n")
			if got := seedValidationCarry(root, ".pose/results/v.json", "strict"); got != first {
				t.Fatalf("N601: seeded %q, want the farther whole run %q", got, first)
			}
		})
	}
}

// Batch round 34, prepare N602: on Unix a path Git names may end in a
// carriage return, which is kept; only the line feed Git appends goes.
func TestAGitPathKeepsItsCarriageReturnOnUnix(t *testing.T) {
	got := gitOutputLine([]byte("/repo/.git\r\n"))
	want := "/repo/.git\r"
	if runtime.GOOS == "windows" {
		want = "/repo/.git"
	}
	if got != want {
		t.Fatalf("N602: %q read as %q, want %q", "/repo/.git\\r\\n", got, want)
	}
	if got := gitOutputLine([]byte("/repo/.git  \n")); got != "/repo/.git  " {
		t.Fatalf("Common5: trailing spaces lost: %q", got)
	}
}
