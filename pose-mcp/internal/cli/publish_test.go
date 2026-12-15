package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

type publishLines struct{ lines []string }

func (p *publishLines) ContractLine(s string) { p.lines = append(p.lines, s) }
func (p *publishLines) Failure(s string)      { p.lines = append(p.lines, "FAIL "+s) }

// Spec pose-operator-scripts-become-verbs R1: the steps run in order, the
// changed index is committed under the spec's trailer, the branch is pushed,
// and the first failing step stops the rest and is named.
func TestPublishRunsTheStepsInOrder(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	git("remote", "add", "origin", remote)
	saved := publishRunner
	t.Cleanup(func() { publishRunner = saved })
	var ran []string
	failAt := ""
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		if name == "git" {
			return saved(dir, env, name, args...)
		}
		ran = append(ran, args[0])
		if args[0] == "index" {
			os.MkdirAll(filepath.Join(root, ".pose/indexes"), 0o755)
			os.WriteFile(filepath.Join(root, ".pose/indexes/spec-graph.json"), []byte("{\"n\":"+strings.Repeat("1", len(ran))+"}\n"), 0o644)
		}
		if args[0] == failAt {
			return 3, "line one\nthe reason"
		}
		return 0, "ok"
	}
	var lines publishLines
	if code := publishSteps(root, "alpha", "origin", &lines); code != 0 {
		t.Fatalf("publish: %v", lines.lines)
	}
	if strings.Join(ran, ",") != "validate,lint-spec,index,check" {
		t.Fatalf("the steps ran as %v", ran)
	}
	msg, _ := exec.Command("git", "-C", root, "log", "-1", "--format=%s|%(trailers:key=POSE-Spec,valueonly,separator=)").Output()
	if strings.TrimSpace(string(msg)) != "chore(pose): index alpha|alpha" {
		t.Fatalf("the index commit: %q", msg)
	}
	head, _ := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	pushed, _ := exec.Command("git", "-C", remote, "rev-parse", "main").Output()
	if string(head) != string(pushed) {
		t.Fatalf("the branch was not pushed: %s %s", head, pushed)
	}
	// The first failing step stops the rest and is named.
	steps := []string{"validate", "lint-spec", "index", "check"}
	for i, step := range steps {
		ran, failAt, lines = nil, step, publishLines{}
		if code := publishSteps(root, "alpha", "origin", &lines); code == 0 || strings.Join(ran, ",") != strings.Join(steps[:i+1], ",") || !strings.Contains(strings.Join(lines.lines, "\n"), "step "+step+" failed (exit 3)") || !strings.Contains(strings.Join(lines.lines, "\n"), "the reason") {
			t.Fatalf("a failing %s: %v %v", step, ran, lines.lines)
		}
	}
	// An index that changed with no spec is not committed untrailed.
	ran, failAt, lines = nil, "", publishLines{}
	if code := publishSteps(root, "", "origin", &lines); code == 0 || !strings.Contains(strings.Join(lines.lines, "\n"), "step index-commit failed") {
		t.Fatalf("an untrailed index commit: %v", lines.lines)
	}
}

// Batch round 28, F01 and F03: the plan is said before any step and
// --dry-run changes nothing; a dirty tree is refused before the build, and a
// HEAD that moves while the steps run is not pushed.
func TestPublishBindsOneCleanCommitAndSaysItsPlan(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	git("remote", "add", "origin", remote)
	saved := publishRunner
	t.Cleanup(func() { publishRunner = saved })
	ran := 0
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		ran++
		return 0, "ok"
	}
	var plan publishLines
	if code := publishPlan(root, "alpha", "origin", &plan); code != 0 || len(plan.lines) != 1 || !strings.HasPrefix(plan.lines[0], "publish.plan=build, validate --strict, lint-spec alpha") || !strings.Contains(plan.lines[0], "to origin refs/heads/") {
		t.Fatalf("F01: the plan: %d %v", code, plan.lines)
	}
	if ran != 0 {
		t.Fatal("F01: --dry-run ran a step")
	}
	// A dirty tree: nothing runs.
	os.WriteFile(filepath.Join(root, "stray.txt"), []byte("x"), 0o644)
	var dirty publishLines
	if code := publishSteps(root, "alpha", "origin", &dirty); code == 0 || ran != 0 || !strings.Contains(strings.Join(dirty.lines, "\n"), "uncommitted changes") {
		t.Fatalf("F03: a dirty tree was published: %d ran=%d %v", code, ran, dirty.lines)
	}
	os.Remove(filepath.Join(root, "stray.txt"))
	// HEAD moves during validation: nothing is pushed.
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		if args[0] == "validate" {
			os.WriteFile(filepath.Join(root, "late.txt"), []byte("late"), 0o644)
			git("add", "late.txt")
			git("commit", "-q", "-m", "late")
		}
		return 0, "ok"
	}
	var moved publishLines
	if code := publishSteps(root, "alpha", "origin", &moved); code == 0 || !strings.Contains(strings.Join(moved.lines, "\n"), "HEAD moved") {
		t.Fatalf("F03: a HEAD that moved was published: %d %v", code, moved.lines)
	}
	if out, err := exec.Command("git", "-C", remote, "rev-parse", "--verify", "-q", "refs/heads/main").Output(); err == nil {
		t.Fatalf("F03: something was pushed: %s", out)
	}
	if !strings.HasPrefix(moved.lines[0], "publish.plan=") {
		t.Fatalf("F01: the plan was not said first: %v", moved.lines)
	}
}

// TestPublishBuildsTheEngineReproducibly covers spec
// pose-validation-and-review-cost-less R2: in a repository that holds the
// engine, publish builds it without the checkout's paths or VCS stamp, so two
// builds of one source have one identity.
func TestPublishBuildsTheEngineReproducibly(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	git("remote", "add", "origin", remote)
	if err := os.MkdirAll(filepath.Join(root, "pose-mcp", "cmd", "pose"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(root, "pose-mcp", "cmd", "pose", "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644)
	git("add", "-A")
	git("commit", "-q", "-m", "engine source", "-m", "POSE-Spec: alpha")
	saved := publishRunner
	t.Cleanup(func() { publishRunner = saved })
	var build []string
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		if name == "go" {
			build = args
		}
		return 0, "ok"
	}
	var lines publishLines
	publishSteps(root, "alpha", "origin", &lines)
	got := strings.Join(build, " ")
	if !strings.HasPrefix(got, "build -trimpath -buildvcs=false -o ") || !strings.HasSuffix(got, " ./cmd/pose") {
		t.Fatalf("R2: publish built the engine with %q", got)
	}
}

// TestPublishCommitsTheIndexUnderPOSEIndex covers spec
// pose-index-commits-carry-pose-index R1: with no --spec, a publish whose
// index changed commits it under POSE-Index, the generation the step
// published, and no spec, and pushes it.
func TestPublishCommitsTheIndexUnderPOSEIndex(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	// The real index takes the transfer lock, which a project ignores.
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".pose/transfers/.authority-transfer.lock\n"), 0o644)
	git("add", ".gitignore")
	git("commit", "-qm", "ignore the transfer lock", "-m", "POSE-Spec: alpha")
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	git("remote", "add", "origin", remote)
	saved := publishRunner
	t.Cleanup(func() { publishRunner = saved })
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		if name == "git" {
			return saved(dir, env, name, args...)
		}
		if args[0] == "index" {
			var out bytes.Buffer
			return cmdIndex(root, nil, &out, &out), out.String()
		}
		return 0, "ok"
	}
	var lines publishLines
	if code := publishSteps(root, "", "origin", &lines); code != 0 {
		t.Fatalf("R1: publish: %v", lines.lines)
	}
	body, _ := exec.Command("git", "-C", root, "log", "-1", "--format=%B").Output()
	generations, specToo := posemodel.IndexCommitTrailers(string(body))
	if len(generations) != 1 || specToo {
		t.Fatalf("R1: the index commit is not a POSE-Index commit: %q", body)
	}
	if want, _ := posemodel.CurrentIndexGenerationID(root); generations[0] != want {
		t.Fatalf("R1: the trailer names %s, the descriptor %s", generations[0], want)
	}
	head, _ := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	pushed, _ := exec.Command("git", "-C", remote, "rev-parse", "main").Output()
	if string(head) != string(pushed) {
		t.Fatalf("R1: the index commit was not pushed")
	}
}

// TestAFailedPublishNamesWhereItsValidationIsKept covers spec
// pose-operator-flow-gaps-of-2026-12-15 R6: the publication's validation
// writes its results in the live checkout's git directory; a failure names
// that file, which outlives the scratch, and a pass leaves none.
func TestAFailedPublishNamesWhereItsValidationIsKept(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	git("remote", "add", "origin", remote)
	saved := publishRunner
	t.Cleanup(func() { publishRunner = saved })
	failing := true
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		if name == "git" {
			return saved(dir, env, name, args...)
		}
		if args[0] == "validate" {
			if publishStepKeep == nil {
				t.Fatal("R6: the validation's output is not kept")
			}
			publishStepKeep.Write([]byte("--- FAIL: TestA (0.00s)\n    a_test.go:9: boom\n"))
			if failing {
				return 1, "failed: m/go/test (TestA)"
			}
		}
		return 0, "ok"
	}
	raw, err := exec.Command("git", "-C", root, "rev-parse", "--absolute-git-dir").Output()
	if err != nil {
		t.Fatal(err)
	}
	gitDir := strings.TrimSpace(string(raw))
	kept := filepath.Join(gitDir, "pose-publish", "validation.log")
	var lines publishLines
	if code := publishSteps(root, "alpha", "origin", &lines); code == 0 {
		t.Fatal("R6: a failed validation published")
	}
	all := strings.Join(lines.lines, "\n")
	if !strings.Contains(all, "the whole validation output is kept in "+kept) || !strings.Contains(all, "failed: m/go/test (TestA)") {
		t.Fatalf("R6: the failure does not name where the validation is kept:\n%s", all)
	}
	if raw, err := os.ReadFile(kept); err != nil || !strings.Contains(string(raw), "a_test.go:9: boom") {
		t.Fatalf("R6: the validation was not kept: %v", err)
	}
	failing = false
	lines = publishLines{}
	if code := publishSteps(root, "alpha", "origin", &lines); code != 0 {
		t.Fatalf("R6: publish: %v", lines.lines)
	}
	if _, err := os.Stat(kept); !os.IsNotExist(err) {
		t.Fatalf("R6: a passing validation left its record: %v", err)
	}
}

// TestAStepsWholeOutputReachesTheKeep covers R6 in the runner itself: the
// keep receives the step's whole output, past the bounded tail.
func TestAStepsWholeOutputReachesTheKeep(t *testing.T) {
	var keep bytes.Buffer
	publishStepKeep = &keep
	t.Cleanup(func() { publishStepKeep = nil })
	if code, _ := publishRunner(t.TempDir(), nil, "git", "--version"); code != 0 || !strings.Contains(keep.String(), "git version") {
		t.Fatalf("R6: the keep did not receive the step's output: %d %q", code, keep.String())
	}
}
