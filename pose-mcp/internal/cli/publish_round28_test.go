package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 28, F11: a step's output is kept as a bounded, sanitized tail.
func TestAPublishStepKeepsABoundedTail(t *testing.T) {
	t.Parallel()
	tail := &publishTail{limit: 16}
	tail.Write([]byte(strings.Repeat("x", 100)))
	tail.Write([]byte(" end\x1b[2J\n"))
	got := tail.String()
	if len(tail.buf) > 16 || !strings.Contains(got, "end?[2J") || !strings.HasPrefix(got, "(earlier output not kept)") {
		t.Fatalf("F11: the tail is %q (%d bytes kept)", got, len(tail.buf))
	}
}

// Batch round 28, F14 and F16: a closed spec is refused before the index is
// regenerated, and a path that changed during the publication outside the
// index it produced is not committed under the spec.
func TestPublishRefusesAClosedSpecAndForeignIndexPaths(t *testing.T) {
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
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		if name == "git" {
			return saved(dir, env, name, args...)
		}
		ran = append(ran, args[0])
		if args[0] == "index" {
			os.MkdirAll(filepath.Join(root, ".pose/indexes"), 0o755)
			os.WriteFile(filepath.Join(root, ".pose/indexes/spec-graph.json"), []byte("{\"n\":1}\n"), 0o644)
			os.WriteFile(filepath.Join(root, ".pose/indexes/foreign.json"), []byte("{}\n"), 0o644)
		}
		return 0, "ok"
	}
	var closed publishLines
	if code := publishSteps(root, "gamma", "origin", &closed); code == 0 || len(ran) != 0 || !strings.Contains(strings.Join(closed.lines, "\n"), "is closed") {
		t.Fatalf("F14: a closed spec's index commit was attempted: %d %v %v", code, ran, closed.lines)
	}
	head, _ := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	var foreign publishLines
	if code := publishSteps(root, "alpha", "origin", &foreign); code == 0 || !strings.Contains(strings.Join(foreign.lines, "\n"), "foreign.json") {
		t.Fatalf("F16: a foreign index path was committed: %d %v", code, foreign.lines)
	}
	if after, _ := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output(); string(after) != string(head) {
		t.Fatal("F16: the refused index commit moved HEAD")
	}
}
