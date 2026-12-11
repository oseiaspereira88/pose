package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
