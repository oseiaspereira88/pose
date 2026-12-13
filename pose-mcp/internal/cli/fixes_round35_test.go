package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fixesRound35Repo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=o", "-c", "user.email=o@o"}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(args, err, string(out))
		}
	}
	run("init", "-q", "-b", "main")
	os.MkdirAll(filepath.Join(root, "nested", "mod"), 0o755)
	os.WriteFile(filepath.Join(root, "nested", "mod", "gone.go"), []byte("package mod\n"), 0o644)
	os.WriteFile(filepath.Join(root, "gone.go"), []byte("package top\n"), 0o644)
	run("add", "-A")
	run("commit", "-qm", "base")
	return root
}

// Batch round 35, operator Tag8: a tag sharing the lane's name does not
// hide the lane.
func TestALaneIsKnownBesideATagOfItsName(t *testing.T) {
	root := fixesRound35Repo(t)
	for _, args := range [][]string{{"checkout", "-q", "-b", fixesBranchPrefix + "x"}, {"tag", fixesBranchPrefix + "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(args, err, string(out))
		}
	}
	if got := laneOf(root); got != "x" {
		t.Fatalf("Tag8: the lane beside a tag of its name reads as %q", got)
	}
}

// Batch round 35, operator Path8: a tracked file deleted in a nested
// module resolves in the module, not to a same-named file at the Git top.
func TestADeletedNestedPathResolvesInTheModule(t *testing.T) {
	root := fixesRound35Repo(t)
	module := filepath.Join(root, "nested", "mod")
	os.Remove(filepath.Join(module, "gone.go"))
	wd, _ := os.Getwd()
	if err := os.Chdir(module); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	rel, err := lanePath(filepath.Join(root, "nested"), "gone.go")
	if err != nil || rel != "mod/gone.go" {
		t.Fatalf("Path8: the deleted module file resolved to %q (%v)", rel, err)
	}
}

// Batch round 35, operator Relative8: with diff.relative=true the nested
// index commit is still compared from the repository's top.
func TestANestedIndexCommitIgnoresRelativeDiffs(t *testing.T) {
	global := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(global, []byte("[diff]\n\trelative = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	project, remote := publishFixture(t, true, func(name, dir, p string) (int, string) {
		if name == "index" {
			os.WriteFile(filepath.Join(p, ".pose/indexes/spec-graph.json"), []byte("{\"n\":3}\n"), 0o644)
		}
		return 0, "ok"
	})
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	var lines publishLines
	if code := publishSteps(project, "alpha", "origin", &lines); code != 0 {
		t.Fatalf("Relative8: the nested index commit was refused under diff.relative: %v", lines.lines)
	}
	if out, err := exec.Command("git", "-C", remote, "show", "main:proj/.pose/indexes/spec-graph.json").Output(); err != nil || string(out) != "{\"n\":3}\n" {
		t.Fatalf("Relative8: the index commit was not pushed: %v %q", err, out)
	}
}

// Batch round 35, operator Blob8: an index file edited after the inventory
// and before it is staged is not committed.
func TestAnIndexEditedBeforeItIsStagedIsNotCommitted(t *testing.T) {
	project, _ := publishFixture(t, true, func(name, dir, p string) (int, string) {
		if name == "index" {
			os.WriteFile(filepath.Join(p, ".pose/indexes/spec-graph.json"), []byte("{\"n\":4}\n"), 0o644)
		}
		return 0, "ok"
	})
	betweenIndexInventoryAndAdd = func(root string) {
		os.WriteFile(filepath.Join(root, ".pose/indexes/spec-graph.json"), []byte("{\"forged\":true}\n"), 0o644)
	}
	t.Cleanup(func() { betweenIndexInventoryAndAdd = nil })
	var lines publishLines
	if code := publishSteps(project, "alpha", "origin", &lines); code == 0 || !strings.Contains(strings.Join(lines.lines, "\n"), "edited after the index produced it") {
		t.Fatalf("Blob8: an index edited before it was staged was committed: %d %v", code, lines.lines)
	}
}
