package cli

import (
	"bytes"
	"github.com/harne8/pose-mcp/internal/pose"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func mutationFixture(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("fixture needs sh")
	}
	root := commitFixtureRepo(t)
	writeCloseoutCLIFile(t, root, ".pose/specs/alpha/spec.md", `---
slug: alpha
status: in-progress
created_at: 2026-12-15
---
## 2. Requirements
- R1: detects
- R2: ignores
- R3: no witness
## 6. Validation
### Requirement trace
- R1 [satisfied] test:T mutants:[{"file":"m/data","test":"T","original":"one","replacement":"two"}]
- R2 [satisfied] test:T mutants:[{"file":"m/data","test":"T","original":"one","replacement":"other"}]
- R3 [satisfied] test:T
`)
	writeCloseoutCLIFile(t, root, ".pose/indexes/validation-matrix.json", `{"moduleOverrides":{"m":{"mutationTest":{"program":"sh","args":["test.sh","{test}"],"pass":"ok {test} ","fail":"bad {test} "}}}}`)
	writeCloseoutCLIFile(t, root, "m/test.sh", `test "$1" = T || exit 2
test ! -f residue || exit 3
touch residue
if grep -q two data; then echo "bad $1 result"; exit 1; fi
echo "ok $1 result"
`)
	writeCloseoutCLIFile(t, root, "m/data", "one")
	fixtureGit(t, root, "add", ".")
	fixtureGit(t, root, "commit", "-qm", "mutation fixture")
	return root
}

func TestTraceReplayIsolatedAndPinned(t *testing.T) {
	t.Parallel()
	root := mutationFixture(t)
	pin := fixtureGit(t, root, "rev-parse", "HEAD")
	writeCloseoutCLIFile(t, root, "m/data", "dirty")
	var out, errs bytes.Buffer
	code := cmdTraceReplay(root, []string{"alpha", "--commit", pin}, &out, &errs)
	if code != 1 || !strings.Contains(out.String(), pin+" killed") || !strings.Contains(out.String(), pin+" survived") || errs.Len() != 0 {
		t.Fatalf("%d: %s / %s", code, out.String(), errs.String())
	}
	if raw, err := os.ReadFile(filepath.Join(root, "m/data")); err != nil || string(raw) != "dirty" {
		t.Fatalf("live checkout changed: %s %v", raw, err)
	}
	if n := strings.Count(fixtureGit(t, root, "worktree", "list", "--porcelain"), "worktree "); n != 1 {
		t.Fatalf("left %d worktrees", n)
	}
}

func TestTraceReplayRejectsAmbiguousAndMissingOutcomes(t *testing.T) {
	t.Parallel()
	root := mutationFixture(t)
	writeCloseoutCLIFile(t, root, "m/data", "aaa")
	writeCloseoutCLIFile(t, root, "m/test.sh", "exit 1")
	fixtureGit(t, root, "commit", "-qam", "broken fixture")
	r := mutationReplay{root: root, commit: fixtureGit(t, root, "rev-parse", "HEAD"), scratch: t.TempDir()}
	m := pose.TraceMutation{File: "m/data", Test: "T", Original: "aa", Replacement: "z"}
	matrix := validationMatrix{ModuleOverrides: map[string]validationOverride{"m": {MutationTest: &mutationTest{Program: "sh", Args: []string{"test.sh", "{test}"}, Pass: "ok {test} ", Fail: "bad {test} "}}}}
	if _, err := r.run(matrix, m); err == nil || !strings.Contains(err.Error(), "exactly once") {
		t.Fatal(err)
	}
	m.Original = "aaa"
	if _, err := r.run(matrix, m); err == nil || !strings.Contains(err.Error(), "no unique") {
		t.Fatal(err)
	}
}

func TestTraceReplayCheckAndBatchReadLastObservation(t *testing.T) {
	t.Parallel()
	root := mutationFixture(t)
	batch := reviewBatch{Worktree: root, Scopes: []reviewBatchScope{{Slug: "alpha"}}}
	rows := batchMutationStatuses(root, &batch)
	if len(rows) != 3 || rows[0].Outcome != "not-replayed" || rows[2].Outcome != "none" {
		t.Fatalf("%+v", rows)
	}
	var out, errs bytes.Buffer
	cmdTraceReplay(root, []string{"alpha", "--commit", "HEAD"}, &out, &errs)
	rows = batchMutationStatuses(root, &batch)
	if len(rows) != 3 || rows[0].Outcome != "killed" || !rows[1].Warning || rows[1].Outcome != "survived" {
		t.Fatalf("%+v %s", rows, errs.String())
	}
	batch.MutationStatus = rows
	for _, asJSON := range []bool{false, true} {
		out.Reset()
		reportBatch(&out, &errs, "status", &batch, nil, asJSON)
		if !strings.Contains(out.String(), "survived") || !strings.Contains(out.String(), "warning") {
			t.Fatal(out.String())
		}
	}
	out.Reset()
	checker := nativeChecker{root: root, stdout: &out}
	checker.checkSpecs()
	if checker.warnings < 1 || !strings.Contains(out.String(), "survived") || !strings.Contains(out.String(), "killed") || !strings.Contains(out.String(), "R3 none") {
		t.Fatal(out.String())
	}
	spec, err := pose.Specs((pose.Store{Root: root})).Get("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if status := mutationStatuses(root, "alpha", strings.ReplaceAll(spec.Body, "two", "changed")); status[0].Outcome != "not-replayed" {
		t.Fatal(status)
	}
}
