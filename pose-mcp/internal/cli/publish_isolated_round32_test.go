package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 32, operator N2: the gates run in checkouts detached at the
// commit they judge, the start for validation and the pushed commit for the
// check; only the index runs in the live checkout.
func TestThePublishGatesRunInTheirOwnCheckout(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	git("remote", "add", "origin", remote)
	out := func(args ...string) string {
		raw, _ := exec.Command("git", append([]string{"-C", root}, args...)...).Output()
		return strings.TrimSpace(string(raw))
	}
	start := out("rev-parse", "HEAD")
	saved := publishRunner
	t.Cleanup(func() { publishRunner = saved })
	headOf := func(dir string) string {
		out, _ := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
		return strings.TrimSpace(string(out))
	}
	seen := map[string]string{}
	inRoot := map[string]bool{}
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		if name == "git" {
			return saved(dir, env, name, args...)
		}
		seen[args[0]] = headOf(dir)
		inRoot[args[0]] = filepath.Clean(dir) == filepath.Clean(root)
		if args[0] == "index" {
			os.MkdirAll(filepath.Join(root, ".pose/indexes"), 0o755)
			os.WriteFile(filepath.Join(root, ".pose/indexes/spec-graph.json"), []byte("{\"n\":2}\n"), 0o644)
		}
		return 0, "ok"
	}
	var lines publishLines
	if code := publishSteps(root, "alpha", "origin", &lines); code != 0 {
		t.Fatalf("publish: %v", lines.lines)
	}
	pushed := out("rev-parse", "HEAD")
	if inRoot["validate"] || seen["validate"] != start || inRoot["lint-spec"] || seen["lint-spec"] != start {
		t.Fatalf("N2: validation did not run in a checkout of the start: %v %v", seen, inRoot)
	}
	if inRoot["check"] || seen["check"] != pushed || pushed == start {
		t.Fatalf("N2: the check did not run in a checkout of the pushed commit: %v %v", seen, inRoot)
	}
	if !inRoot["index"] {
		t.Fatal("the index was not generated in the live checkout")
	}
	if list := out("worktree", "list", "--porcelain"); strings.Count(list, "worktree ") != 1 {
		t.Fatalf("the gate checkouts are still registered:\n%s", list)
	}
}
