package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestAPrepareValidatesWithTheEngineOfTheBatchHead covers spec
// pose-validation-and-review-cost-less R3: in a repository that holds the
// engine, the batch validation runs the engine built from the batch head,
// built as publish builds it; elsewhere it runs in this process.
func TestAPrepareValidatesWithTheEngineOfTheBatchHead(t *testing.T) {
	saved := publishRunner
	t.Cleanup(func() { publishRunner = saved })
	type call struct{ dir, name, args string }
	var calls []call
	built := ""
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		calls = append(calls, call{dir, name, strings.Join(args, " ")})
		if name == "go" && len(args) > 4 {
			built = args[4]
		}
		return 0, "ok"
	}
	wt := t.TempDir()
	if err := os.MkdirAll(filepath.Join(wt, "pose-mcp", "cmd", "pose"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := batchValidate(wt, []string{"validate", "--strict", "--json-out", "x.json", "--carry"})
	if code != 0 {
		t.Fatalf("R3: %d %s", code, errOut)
	}
	if len(calls) != 2 {
		t.Fatalf("R3: the calls were %+v", calls)
	}
	if calls[0].name != "go" || calls[0].dir != filepath.Join(wt, "pose-mcp") || !strings.HasPrefix(calls[0].args, "build -trimpath -buildvcs=false -o ") {
		t.Fatalf("R3: the engine was not built from the batch head as publish builds it: %+v", calls[0])
	}
	// The binary is read from the arguments as passed, not split again on
	// spaces, which a TMPDIR may hold (batch round 46, cost F5).
	bin := built
	if calls[1].name != bin || calls[1].dir != wt || calls[1].args != "validate --strict --json-out x.json --carry" {
		t.Fatalf("R3: the validation did not run the batch head's engine: %+v", calls[1])
	}
	// A failed build is the step's failure, and nothing is validated.
	calls = nil
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		calls = append(calls, call{dir, name, strings.Join(args, " ")})
		return 2, "compile error"
	}
	if code, _, errOut := batchValidate(wt, []string{"validate"}); code != 2 || !strings.Contains(errOut, "compile error") || len(calls) != 1 {
		t.Fatalf("R3: a failed build: %d %q %+v", code, errOut, calls)
	}
	// The failure loses URL credentials and terminal controls, as publish
	// shows its own (batch round 48, cost N7).
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		return 1, "fetching https://user:s3cret@example.com/mod\x1b[31m failed"
	}
	if _, _, errOut := batchValidate(wt, []string{"validate"}); strings.Contains(errOut, "s3cret") || strings.Contains(errOut, "\x1b") {
		t.Fatalf("N7: a failed build showed a credential or a control: %q", errOut)
	}
}

// TestTheEngineIsBuiltToANameWindowsCanStart covers batch round 48, cost
// N1: on Windows the scratch engine is pose.exe, which os/exec can start;
// elsewhere it is pose.
func TestTheEngineIsBuiltToANameWindowsCanStart(t *testing.T) {
	t.Parallel()
	if got := engineBinaryName("windows"); got != "pose.exe" {
		t.Fatalf("N1: the Windows engine is %q", got)
	}
	for _, goos := range []string{"linux", "darwin"} {
		if got := engineBinaryName(goos); got != "pose" {
			t.Fatalf("N1: the %s engine is %q", goos, got)
		}
	}
	if want := engineBinaryName(runtime.GOOS); filepath.Base(engineBuildArgs(filepath.Join("s", want))[4]) != want {
		t.Fatal("N1: the build does not write the engine's name")
	}
}

// TestTheBatchEngineIsNamedAbsolutelyUnderARelativeTMPDIR covers batch round
// 54, cost N8: the engine is built to, and run from, one absolute path when
// TMPDIR is relative.
func TestTheBatchEngineIsNamedAbsolutelyUnderARelativeTMPDIR(t *testing.T) {
	saved := publishRunner
	t.Cleanup(func() { publishRunner = saved })
	built := ""
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		if name == "go" && len(args) > 4 {
			built = args[4]
		}
		return 0, "ok"
	}
	wt := t.TempDir()
	if err := os.MkdirAll(filepath.Join(wt, "pose-mcp", "cmd", "pose"), 0o755); err != nil {
		t.Fatal(err)
	}
	bin, code, out := buildEngineAt(wt, "rel-scratch")
	if code != 0 || !filepath.IsAbs(bin) || built != bin {
		t.Fatalf("N8: built %q, returned %q (%d %s)", built, bin, code, out)
	}
}

// TestPublishNamesItsEngineAbsolutely covers batch round 55, cost N8: the
// path publish builds to is absolute under a relative scratch.
func TestPublishNamesItsEngineAbsolutely(t *testing.T) {
	t.Parallel()
	bin, err := engineBinaryPath("rel-scratch")
	if err != nil || !filepath.IsAbs(bin) {
		t.Fatalf("N8: %q %v", bin, err)
	}
}

// TestValidateNamesItsFailedChecksLast covers spec
// pose-operator-flow-gaps-of-2026-12-15 R2: a failing check is named by its
// full ID after the counts, in the last lines a publish failure shows.
func TestValidateNamesItsFailedChecksLast(t *testing.T) {
	t.Parallel()
	f := newCarryFixture(t, "")
	f.write("a/fail", "x\n")
	f.commit("fail a")
	code, out, _ := f.validate()
	if code == 0 {
		t.Fatalf("R2: a failing check passed: %s", out)
	}
	if tail := scrubbedOutputTail(out); !strings.Contains(tail, "failed: a/go/ok\n") && !strings.HasSuffix(tail, "failed: a/go/ok") {
		t.Fatalf("R2: the publish tail does not name the failed check:\n%s", tail)
	}
	// R5: a go test check names, in the same line, the tests that failed in
	// it, so the publish tail says which to look at with no rerun.
	f.write("a/fail", "=== RUN   TestA\n--- FAIL: TestA (0.00s)\n    a_test.go:9: boom\n=== RUN   TestB\n    --- FAIL: TestB/sub (0.00s)\nFAIL\tm/b [build failed]\n"+strings.Repeat("ok  \tm/c\t0.01s\n", 12)+"FAIL\n")
	f.commit("fail a with tests")
	code, out, _ = f.validate()
	if tail := scrubbedOutputTail(out); code == 0 || !strings.Contains(tail, "failed: a/go/ok (TestA, TestB/sub, m/b build failed)") {
		t.Fatalf("R5: the publish tail does not name the failed tests:\n%s", tail)
	}
	// The check's excerpt holds the failure's own lines, which its last ten
	// lines do not.
	if !strings.Contains(out, "a_test.go:9: boom") {
		t.Fatalf("R5: the failed check does not show its failure:\n%s", out)
	}
}

// TestFailedTestsInBoundsItsList covers R5: the names are unique and at most
// five, then +N, and a panic is named.
func TestFailedTestsInBoundsItsList(t *testing.T) {
	t.Parallel()
	out := ""
	for _, n := range []string{"T1", "T2", "T1", "T3", "T4", "T5", "T6", "T7"} {
		out += "--- FAIL: " + n + " (0.00s)\n"
	}
	if got := failedTestsIn(out); got != "T1, T2, T3, T4, T5, +2" {
		t.Fatalf("R5: %q", got)
	}
	if got := failedTestsIn("panic: runtime error\n"); got != "panic" {
		t.Fatalf("R5: a panic: %q", got)
	}
	if got := failedTestsIn("exit status 1\n"); got != "" {
		t.Fatalf("R5: a check with no go test failure: %q", got)
	}
}

// TestAFailedCheckShowsItsFailuresNotItsLastLines covers R5: a go test check
// that failed shows each failure with the lines it printed, not the
// package's closing lines.
func TestAFailedCheckShowsItsFailuresNotItsLastLines(t *testing.T) {
	t.Parallel()
	out := "=== RUN   TestA\n    a_test.go:9: boom\n--- FAIL: TestA (0.00s)\n    a_test.go:10: why\n=== RUN   TestB\n--- PASS: TestB (0.00s)\nFAIL\nFAIL\tm/a\t0.01s\nok  \tm/b\t0.01s\nFAIL\n"
	if got := failureExcerpt(out); got != "--- FAIL: TestA (0.00s)\n    a_test.go:10: why" {
		t.Fatalf("R5: %q", got)
	}
	if got := failureExcerpt("one\ntwo\n"); got != "one\ntwo" {
		t.Fatalf("R5: a check with no go test failure keeps its last lines: %q", got)
	}
	long := "--- FAIL: TestL (0.00s)\n" + strings.Repeat("    x\n", 100)
	if got := strings.Split(failureExcerpt(long), "\n"); len(got) != failureExcerptLines+1 || got[len(got)-1] != "…" {
		t.Fatalf("R5: the excerpt is not bounded: %d lines", len(got))
	}
}

// TestAPackageThatFailedWithNoTestIsNamed covers spec
// pose-a-failed-package-is-named R1: a package whose test binary exited
// with no failure named in it (os.Exit, log.Fatal, a detected race) is named
// in the summary, and the excerpt shows the lines that preceded its result;
// a package whose tests failed is named by its tests only.
func TestAPackageThatFailedWithNoTestIsNamed(t *testing.T) {
	t.Parallel()
	output := strings.Join([]string{
		"ok  \tgithub.com/x/a\t0.1s",
		"some setup noise",
		"TestMain: the fixture server did not start",
		"FAIL\tgithub.com/x/b\t0.2s",
		"--- FAIL: TestC (0.00s)",
		"    c_test.go:9: wrong",
		"FAIL",
		"FAIL\tgithub.com/x/c\t0.3s",
		"ok  \tgithub.com/x/d\t0.1s",
		"FAIL",
	}, "\n")
	if got := failedTestsIn(output); got != "github.com/x/b, TestC" {
		t.Fatalf("R1: the summary names %q", got)
	}
	excerpt := failureExcerpt(output)
	for _, want := range []string{"the fixture server did not start", "FAIL\tgithub.com/x/b\t0.2s", "c_test.go:9: wrong"} {
		if !strings.Contains(excerpt, want) {
			t.Fatalf("R1: the excerpt misses %q:\n%s", want, excerpt)
		}
	}
	if strings.Contains(excerpt, "github.com/x/a") || strings.Contains(excerpt, "FAIL\tgithub.com/x/c") {
		t.Fatalf("R1: the excerpt shows what did not fail on its own:\n%s", excerpt)
	}
}
