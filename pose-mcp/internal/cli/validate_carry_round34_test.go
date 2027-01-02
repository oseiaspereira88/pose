package cli

import (
	"encoding/json"
	valcap "github.com/harne8/pose-mcp/internal/validate"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Batch round 34, prepare N601: a nearer kept run that names a check twice,
// or one with no id, is no seed: the search goes on to the farther whole
// run instead of ending at a seed the carry then refuses.
func TestANearerRunWithARepeatedCheckGivesWay(t *testing.T) {
	t.Parallel()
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
			keepForCarry(root, run(first, []checkResult{{ID: "m/s/c"}}))
			second := commit("b")
			keepForCarry(root, run(second, checks))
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
	t.Parallel()
	got := valcap.GitLine([]byte("/repo/.git\r\n"))
	want := "/repo/.git\r"
	if runtime.GOOS == "windows" {
		want = "/repo/.git"
	}
	if got != want {
		t.Fatalf("N602: %q read as %q, want %q", "/repo/.git\\r\\n", got, want)
	}
	if got := valcap.GitLine([]byte("/repo/.git  \n")); got != "/repo/.git  " {
		t.Fatalf("Common5: trailing spaces lost: %q", got)
	}
}

// Batch round 35, prepare N701: a prior required failure whose record lost
// its severity is not carried as an optional one: its module runs again.
func TestACheckRecordWithoutItsSeverityIsNotCarried(t *testing.T) {
	t.Parallel()
	f := newCarryFixture(t, "")
	f.write("b/fail", "x\n")
	f.commit("b fails")
	if code, _, _ := f.validate(); code == 0 {
		t.Fatal("baseline with a failing b must fail")
	}
	path := filepath.Join(f.root, filepath.FromSlash(carryResults))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for _, c := range doc["checks"].([]any) {
		if check := c.(map[string]any); check["module"] == "b" {
			delete(check, "severity")
		}
	}
	edited, _ := json.MarshalIndent(doc, "", "  ")
	os.WriteFile(path, append(edited, '\n'), 0o644)
	f.commit("record")
	f.write("a/changed.go", "package a\n")
	f.commit("change a")
	code, out, run := f.validate("--carry")
	if run.Carry == nil || !run.Carry.Used {
		t.Skipf("the edited record is not a carry base here: %+v", run.Carry)
	}
	if !strings.Contains(run.Carry.Selected["b"], "severity") {
		t.Fatalf("N701: b's record without severity was carried: %+v", run.Carry.Selected)
	}
	if code == 0 || checkOf(run, "b").Severity != "required" {
		t.Fatalf("N701: the required failure did not fail the run: %d %+v %s", code, checkOf(run, "b"), out)
	}
}

// Batch round 35, prepare N706: with every entry stamped alike, the newest
// eight are kept by the time their runs record: the entry just published
// stays and the oldest goes.
func TestThePruneKeepsTheNewestEightOnTiedTimes(t *testing.T) {
	root := t.TempDir()
	carryCacheGit(t, root, "init", "-q", "-b", "main")
	head := func(n int) string { return strings.Repeat(string(rune('0'+n)), 40) }
	run := func(n int) validationRunResult {
		return validationRunResult{SchemaVersion: validationResultSchema, MaterialClean: true, Mode: "strict", GitHead: head(n), Outcome: "pass",
			MatrixSHA256: "m", EngineVersion: "e", GeneratedAt: "2026-12-13T00:00:0" + string(rune('0'+n)) + "Z", Checks: []checkResult{{ID: "m/s/c"}}}
	}
	for n := 0; n < 8; n++ {
		keepForCarry(root, run(n))
	}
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
	// The entry published last records an earlier time than the others
	// (a run kept again): it is still the newest entry.
	last := run(8)
	last.GeneratedAt = "2026-12-12T00:00:00Z"
	keepForCarry(root, last)
	if _, err := os.Lstat(filepath.Join(dir, head(8)+"-strict.json")); err != nil {
		t.Fatalf("N706: the entry just published was pruned: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, head(0)+"-strict.json")); err == nil {
		t.Fatal("N706: the oldest run was kept over a newer one")
	}
	for n := 1; n < 8; n++ {
		if _, err := os.Lstat(filepath.Join(dir, head(n)+"-strict.json")); err != nil {
			t.Fatalf("N706: run %d was pruned: %v", n, err)
		}
	}
}
