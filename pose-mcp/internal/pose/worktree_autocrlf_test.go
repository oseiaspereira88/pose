package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Spec pose-worktree-check-ignores-personal-autocrlf: a file committed with
// CRLF line endings is not reported as changed in a fresh checkout when the
// person's Git configuration sets core.autocrlf=input.
func TestWorktreeDivergenceIgnoresPersonalAutocrlf(t *testing.T) {
	home := t.TempDir()
	global := filepath.Join(home, "gitconfig")
	if err := os.WriteFile(global, []byte("[core]\n\tautocrlf = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	if err := os.WriteFile(filepath.Join(root, "table.tsv"), []byte("a\tb\r\nc\td\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "crlf")
	head := git("rev-parse", "HEAD")
	if err := os.WriteFile(global, []byte("[core]\n\tautocrlf = input\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	paths, err := WorktreeDivergenceFor(root, head, nil, nil)
	if err != nil || len(paths) != 0 {
		t.Fatalf("a CRLF file of a fresh checkout diverged under autocrlf=input: %v %v", paths, err)
	}
	// A real change is still found.
	if err := os.WriteFile(filepath.Join(root, "table.tsv"), []byte("a\tb\r\nchanged\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if paths, err := WorktreeDivergenceFor(root, head, nil, nil); err != nil || len(paths) != 1 {
		t.Fatalf("a changed CRLF file was not found: %v %v", paths, err)
	}
}

// Review of the batch: a fresh checkout made under core.autocrlf=true writes
// CRLF for an LF blob; it is not reported as changed, and a real edit still is.
func TestWorktreeDivergenceIgnoresAutocrlfTrueCheckout(t *testing.T) {
	home := t.TempDir()
	global := filepath.Join(home, "gitconfig")
	if err := os.WriteFile(global, []byte("[core]\n\tautocrlf = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git(root, "init", "-q")
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(root, "add", "-A")
	git(root, "commit", "-q", "-m", "lf")
	head := git(root, "rev-parse", "HEAD")
	if err := os.WriteFile(global, []byte("[core]\n\tautocrlf = true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tree := filepath.Join(t.TempDir(), "checkout")
	git(root, "worktree", "add", "-q", "--detach", tree, head)
	// The fixture's premise is checked, never skipped: a checkout that
	// did not convert would pass the assertions below vacuously (batch
	// round 26, Autocrlf11FixtureRead).
	raw, err := os.ReadFile(filepath.Join(tree, "notes.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "\r\n") {
		t.Fatal("the checkout under autocrlf=true did not convert notes.txt")
	}
	if paths, err := WorktreeDivergenceFor(tree, head, nil, nil); err != nil || len(paths) != 0 {
		t.Fatalf("a fresh checkout under autocrlf=true diverged: %v %v", paths, err)
	}
	// A stat miss forces the content comparison: the converted bytes still
	// match the commit (batch round 26, Autocrlf11FixtureCoverage).
	later := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(filepath.Join(tree, "notes.txt"), later, later); err != nil {
		t.Fatal(err)
	}
	if paths, err := WorktreeDivergenceFor(tree, head, nil, nil); err != nil || len(paths) != 0 {
		t.Fatalf("a converted checkout diverged after a stat miss: %v %v", paths, err)
	}
	if err := os.WriteFile(filepath.Join(tree, "notes.txt"), []byte("one\r\nchanged\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if paths, err := WorktreeDivergenceFor(tree, head, nil, nil); err != nil || len(paths) != 1 {
		t.Fatalf("a changed file was not found under autocrlf=true: %v %v", paths, err)
	}
}

// autocrlfFixture is a repository whose person-level Git configuration the
// test controls; it returns the root, the commit and a setter for that
// configuration.
func autocrlfFixture(t *testing.T, name string, content []byte) (string, string, func(string)) {
	t.Helper()
	global := filepath.Join(t.TempDir(), "gitconfig")
	setGlobal := func(text string) {
		t.Helper()
		if err := os.WriteFile(global, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	setGlobal("[core]\n\tautocrlf = false\n")
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	if err := os.WriteFile(filepath.Join(root, name), content, 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-q", "-m", "fixture")
	return root, git("rev-parse", "HEAD"), setGlobal
}

// Batch round 23, N82: a personal attributes file takes no part in the
// comparison. Under a personal `* ident` a checkout would expand $Id$; the
// committed bytes are still the project's checkout.
func TestPersonalAttributesDoNotDecideTheComparison(t *testing.T) {
	root, head, setGlobal := autocrlfFixture(t, "id.txt", []byte("$Id$\n"))
	attributes := filepath.Join(t.TempDir(), "attributes")
	if err := os.WriteFile(attributes, []byte("* ident\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	setGlobal("[core]\n\tautocrlf = false\n\tattributesFile = " + attributes + "\n")
	if paths, err := WorktreeDivergenceFor(root, head, nil, nil); err != nil || len(paths) != 0 {
		t.Fatalf("N82: a personal attributes file decided the comparison: %v %v", paths, err)
	}
}

// Batch round 23, N83: a file status calls modified only because of the
// person's conversion settings is not reported when its bytes are the
// checkout of its blob; a real edit still is.
func TestStatusDoesNotOverruleTheMaterializedComparison(t *testing.T) {
	root, head, _ := autocrlfFixture(t, "notes.txt", []byte("one\ntwo\n"))
	// The bytes a checkout under core.autocrlf=true writes.
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("one\r\ntwo\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if paths, err := WorktreeDivergenceFor(root, head, nil, nil); err != nil || len(paths) != 0 {
		t.Fatalf("N83: status overruled the materialized comparison: %v %v", paths, err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("one\r\nedited\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if paths, err := WorktreeDivergenceFor(root, head, nil, nil); err != nil || len(paths) != 1 {
		t.Fatalf("N83: a real edit was not found: %v %v", paths, err)
	}
}

// Batch round 23, N84: bytes that only normalize to the blob are not a
// checkout of it. Mixed line endings are what no checkout writes.
func TestNormalizedBytesAreNotACheckout(t *testing.T) {
	root, head, _ := autocrlfFixture(t, "notes.txt", []byte("one\ntwo\n"))
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("one\r\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if paths, err := WorktreeDivergenceFor(root, head, nil, nil); err != nil || len(paths) != 1 {
		t.Fatalf("N84: mixed line endings were taken for a checkout: %v %v", paths, err)
	}
}
