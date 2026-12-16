package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const deriveModule = "example.com/m"

func deriveRecord(t *testing.T, text string) *testRecord {
	t.Helper()
	record, ok := parseTestRecord([]byte(text))
	if !ok {
		t.Fatalf("the record did not parse:\n%s", text)
	}
	return &record
}

func deriveSlice(t *testing.T, id, outcome, text string) *validationEntry {
	t.Helper()
	return &validationEntry{record: deriveRecord(t, text), result: checkResult{ID: id, Outcome: outcome}}
}

func derivePlain(t *testing.T, args ...string) *validationEntry {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+deriveModule+"\n\ngo 1.26\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return &validationEntry{moduleDir: dir, check: validationCheck{Name: "it", Program: "go", Args: args}}
}

func noGoflags(string) string { return "" }

// TestATestRecordIsReadStrictly covers spec
// pose-validate-derives-integration-checks R1: a record is the header, an
// optional shard and go test -list's lines; anything else makes it unusable.
func TestATestRecordIsReadStrictly(t *testing.T) {
	record := deriveRecord(t, "pose-validate-test-record 1\nshard 1 4\nTestA\nExampleB\nok  \t"+deriveModule+"/p\t0.01s\n")
	if record.shardK != 1 || record.shardN != 4 || strings.Join(record.packages[deriveModule+"/p"], ",") != "TestA,ExampleB" {
		t.Fatalf("R1: %+v", record)
	}
	whole := deriveRecord(t, "pose-validate-test-record 1\n?   \t"+deriveModule+"/a\t[no test files]\nTestC\nok  \t"+deriveModule+"/q\t0.01s\n")
	if whole.shardN != 0 || len(whole.packages) != 2 {
		t.Fatalf("R1: %+v", whole)
	}
	for _, bad := range []string{
		"",
		"TestA\nok  \tx\t0.1s\n",
		"pose-validate-test-record 2\nTestA\nok  \tx\t0.1s\n",
		"pose-validate-test-record 1\nTestA\nsome output\nok  \tx\t0.1s\n",
		"pose-validate-test-record 1\nTestA\n",
		"pose-validate-test-record 1\nshard 4 4\nTestA\nok  \tx\t0.1s\n",
		"pose-validate-test-record 1\nshard 0 2\nTestA\nok  \tx\t0.1s\nTestB\nok  \ty\t0.1s\n",
		"pose-validate-test-record 1\nTestA\nok  \tx\t0.1s\nTestB\nok  \tx\t0.1s\n",
	} {
		if _, ok := parseTestRecord([]byte(bad)); ok {
			t.Errorf("R1: an unusable record was read: %q", bad)
		}
	}
}

// TestOnlyAWholePackageCoversAPlainCheck covers R2: a package counts when a
// passing check ran it whole, or when every slice of it passed.
func TestOnlyAWholePackageCoversAPlainCheck(t *testing.T) {
	p := deriveModule + "/p"
	slice := func(k int, outcome string, names ...string) *validationEntry {
		return deriveSlice(t, "s"+string(rune('0'+k)), outcome, "pose-validate-test-record 1\nshard "+string(rune('0'+k))+" 2\n"+strings.Join(names, "\n")+"\nok  \t"+p+"\t0.1s\n")
	}
	complete := coverageOf([]*validationEntry{slice(0, "pass", "TestA"), slice(1, "pass", "TestB")})
	if got := complete[p]; !got.names["TestA"] || !got.names["TestB"] || len(got.sources) != 2 {
		t.Fatalf("R2: two passing slices of two: %+v", got)
	}
	for name, entries := range map[string][]*validationEntry{
		"one slice missing":              {slice(0, "pass", "TestA")},
		"one slice failed":               {slice(0, "pass", "TestA"), slice(1, "fail", "TestB")},
		"a slice twice, another missing": {slice(0, "pass", "TestA"), slice(0, "pass", "TestA")},
	} {
		if _, ok := coverageOf(entries)[p]; ok {
			t.Errorf("R2: %s covered the package", name)
		}
	}
	whole := coverageOf([]*validationEntry{deriveSlice(t, "rest", "pass", "pose-validate-test-record 1\nTestC\nok  \t"+deriveModule+"/q\t0.1s\n")})
	if !whole[deriveModule+"/q"].names["TestC"] {
		t.Fatal("R2: a package run whole was not covered")
	}
}

// TestOnlyAPlainGoTestIsDerived covers R3: go test of named packages with
// -run and -count=1, nothing else.
func TestOnlyAPlainGoTestIsDerived(t *testing.T) {
	ok := [][]string{
		{"test", "./internal/p", "-run", "TestA|TestB", "-count=1"},
		{"test", "./internal/p", "./internal/q", "-run=^TestA$", "-count=1"},
	}
	for _, args := range ok {
		if _, _, plain := plainGoTestSelection(validationCheck{Program: "go", Args: args}, noGoflags); !plain {
			t.Errorf("R3: %v was not read as plain", args)
		}
	}
	bad := [][]string{
		{"test", "-race", "./internal/p", "-run", "TestA", "-count=1"},
		{"test", "./internal/p", "-run", "TestA"},
		{"test", "./internal/p", "-run", "TestA", "-count=2"},
		{"test", "./internal/p", "-count=1"},
		{"test", "./internal/...", "-run", "TestA", "-count=1"},
		{"test", "./internal/p", "-run", "TestA/sub", "-count=1"},
		{"test", "./internal/p", "-run", "TestA", "-count=1", "-v"},
		{"test", "./internal/p", "-run", "(", "-count=1"},
		{"test", "./internal/p", "-run", "TestA", "-count=1", "./internal/q"},
		{"test", "github.com/x/p", "-run", "TestA", "-count=1"},
		{"vet", "./internal/p", "-run", "TestA", "-count=1"},
	}
	for _, args := range bad {
		if _, _, plain := plainGoTestSelection(validationCheck{Program: "go", Args: args}, noGoflags); plain {
			t.Errorf("R3: %v was read as plain", args)
		}
	}
	args := ok[0]
	if _, _, plain := plainGoTestSelection(validationCheck{Program: "go", Args: args, Env: map[string]string{"X": "1"}}, noGoflags); plain {
		t.Error("R3: a check with its own environment was read as plain")
	}
	if _, _, plain := plainGoTestSelection(validationCheck{Program: "go", Args: args}, func(string) string { return "-race" }); plain {
		t.Error("R3: a check under GOFLAGS was read as plain")
	}
	if _, _, plain := plainGoTestSelection(validationCheck{Program: "go", Args: args, Exclusive: true}, noGoflags); plain {
		t.Error("R3: an exclusive check was read as plain")
	}
}

// TestAPlainCheckIsAnsweredByTheSlicesOrRuns covers R4: a plain check whose
// packages the slices covered, and of whose selection one test or more ran,
// passes with the slices named; otherwise it is left to run.
func TestAPlainCheckIsAnsweredByTheSlicesOrRuns(t *testing.T) {
	coverage := coverageOf([]*validationEntry{
		deriveSlice(t, "m/go/test-p-0", "pass", "pose-validate-test-record 1\nshard 0 2\nTestAlpha\nTestBeta\nok  \t"+deriveModule+"/internal/p\t0.1s\n"),
		deriveSlice(t, "m/go/test-p-1", "pass", "pose-validate-test-record 1\nshard 1 2\nTestGamma\nok  \t"+deriveModule+"/internal/p\t0.1s\n"),
		deriveSlice(t, "m/go/rest", "pass", "pose-validate-test-record 1\nTestDelta\nok  \t"+deriveModule+"/internal/q\t0.1s\n"),
	})
	entry := derivePlain(t, "test", "./internal/p", "./internal/q", "-run", "Alpha|Gamma|Delta", "-count=1")
	if !deriveFromSlices(entry, coverage, noGoflags) {
		t.Fatal("R4: a covered check was not derived")
	}
	if entry.result.Outcome != "pass" || strings.Join(entry.result.DerivedFrom, ",") != "m/go/rest,m/go/test-p-0,m/go/test-p-1" || !strings.Contains(entry.result.Output, "the 3 tests") {
		t.Fatalf("R4: %+v", entry.result)
	}
	for name, args := range map[string][]string{
		"an uncovered package": {"test", "./internal/r", "-run", "Alpha", "-count=1"},
		"a selection of none":  {"test", "./internal/p", "-run", "Omega", "-count=1"},
		"a race check":         {"test", "-race", "./internal/p", "-run", "Alpha", "-count=1"},
	} {
		entry := derivePlain(t, args...)
		if deriveFromSlices(entry, coverage, noGoflags) || entry.result.Outcome != "" {
			t.Errorf("R4: %s was derived", name)
		}
	}
}
