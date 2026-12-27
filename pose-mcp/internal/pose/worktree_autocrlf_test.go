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
	isolateGitAmbient(t)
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
	} // Batch round 28, Autocrlf13InputFixture: a fresh linked checkout made
	// under autocrlf=input, not the tree that committed, holds the CRLF
	// bytes and does not diverge; the materialized comparison finds an
	// edit on its own, not through status.
	tree := filepath.Join(t.TempDir(), "checkout")
	git("worktree", "add", "-q", "--detach", tree, head)
	raw, err := os.ReadFile(filepath.Join(tree, "table.tsv"))
	if err != nil || string(raw) != "a\tb\r\nc\td\r\n" {
		t.Fatalf("the checkout under autocrlf=input is not the committed CRLF bytes: %q %v", raw, err)
	}
	if paths, err := WorktreeDivergenceFor(tree, head, nil, nil); err != nil || len(paths) != 0 {
		t.Fatalf("Autocrlf13InputFixture: a fresh checkout under autocrlf=input diverged: %v %v", paths, err)
	}
	if paths, err := gitMaterializedChangesFor(tree, head, nil); err != nil || len(paths) != 0 {
		t.Fatalf("Autocrlf13InputFixture: the materialized comparison found a change in a fresh checkout: %v %v", paths, err)
	}
	if err := os.WriteFile(filepath.Join(tree, "table.tsv"), []byte("a\tb\r\nchanged\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if paths, err := gitMaterializedChangesFor(tree, head, nil); err != nil || len(paths) != 1 || paths[0] != "table.tsv" {
		t.Fatalf("Autocrlf13InputFixture: the materialized comparison missed the edit: %v %v", paths, err)
	}
}

// Review of the batch: a fresh checkout made under core.autocrlf=true writes
// CRLF for an LF blob; it is not reported as changed, and a real edit still is.
func TestWorktreeDivergenceRejectsPersonalConversion(t *testing.T) {
	isolateGitAmbient(t)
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
	if paths, err := WorktreeDivergenceFor(tree, head, nil, nil); err != nil || len(paths) != 1 || paths[0] != "notes.txt" {
		t.Fatalf("personal conversion was accepted: %v %v", paths, err)
	}
	// A stat miss forces the content comparison: the personal conversion still
	// differs from the fixed checkout (batch round 26, Autocrlf11FixtureCoverage).
	later := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(filepath.Join(tree, "notes.txt"), later, later); err != nil {
		t.Fatal(err)
	}
	if paths, err := WorktreeDivergenceFor(tree, head, nil, nil); err != nil || len(paths) != 1 || paths[0] != "notes.txt" {
		t.Fatalf("personal conversion was accepted: %v %v", paths, err)
	}
	if err := os.WriteFile(filepath.Join(tree, "notes.txt"), []byte("one\r\nchanged\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if paths, err := WorktreeDivergenceFor(tree, head, nil, nil); err != nil || len(paths) != 1 {
		t.Fatalf("a changed file was not found under autocrlf=true: %v %v", paths, err)
	}
	// The materialized comparison finds the edit on its own, not only
	// through status (batch round 27, N12FixtureCoverage).
	if paths, err := gitMaterializedChangesFor(tree, head, nil); err != nil || len(paths) != 1 || paths[0] != "notes.txt" {
		t.Fatalf("N12FixtureCoverage: the materialized comparison missed the edit: %v %v", paths, err)
	}
}

// Batch round 27, N12AttributeCoverage: with every ambient attribute source
// isolated, a conversion the project commits (.gitattributes eol=crlf) is
// the checkout the comparison expects, and an LF rewrite is a change.
func TestCommittedAttributeConversionIsTheCheckout(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	root, head, _ := autocrlfFixture(t, ".gitattributes", []byte("*.txt eol=crlf\n"))
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	add := exec.Command("git", "-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "notes")
	if out, err := exec.Command("git", "-C", root, "add", "notes.txt").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if out, err := add.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	// The HEAD lookup is checked where it happens (batch round 28,
	// Autocrlf13FixtureHead).
	headOut, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatalf("rev-parse HEAD: %v", err)
	}
	head = strings.TrimSpace(string(headOut))
	tree := filepath.Join(t.TempDir(), "checkout")
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "--detach", tree, head).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	raw, err := os.ReadFile(filepath.Join(tree, "notes.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "one\r\ntwo\r\n" {
		t.Fatalf("the committed eol=crlf did not convert the checkout: %q", raw)
	}
	if paths, err := gitMaterializedChangesFor(tree, head, nil); err != nil || len(paths) != 0 {
		t.Fatalf("N12AttributeCoverage: the project's own conversion diverged: %v %v", paths, err)
	}
	if err := os.WriteFile(filepath.Join(tree, "notes.txt"), []byte("one\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if paths, err := gitMaterializedChangesFor(tree, head, nil); err != nil || len(paths) != 1 {
		t.Fatalf("N12AttributeCoverage: an edit was not found: %v %v", paths, err)
	}
}

// isolateGitAmbient keeps every person- and system-level Git source out of
// a fixture: the system attributes file and the default user configuration
// and attributes under HOME and XDG_CONFIG_HOME (batch round 28,
// Autocrlf13FixtureIsolation).
func isolateGitAmbient(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	t.Setenv("GIT_ATTR_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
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
	isolateGitAmbient(t)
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

// The fixed policy rejects a personal conversion even if status accepts it.
func TestStatusCannotAuthorizePersonalConversion(t *testing.T) {
	root, head, _ := autocrlfFixture(t, "notes.txt", []byte("one\ntwo\n"))
	// The bytes a checkout under core.autocrlf=true writes.
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("one\r\ntwo\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if paths, err := WorktreeDivergenceFor(root, head, nil, nil); err != nil || len(paths) != 1 || paths[0] != "notes.txt" {
		t.Fatalf("personal conversion was accepted: %v %v", paths, err)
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

func TestFixedReviewConversion(t *testing.T) {
	isolateGitAmbient(t)
	root := snapshotRepo(t, map[string]string{"nested/.gitattributes": "*.txt eol=crlf\n", "nested/file.txt": "one\n", "plain": "two\n"})
	head := snapshotTestGit(t, root, "rev-parse", "HEAD")
	write := func(path, value string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, ".git/info/attributes"), "*.txt eol=lf\nplain eol=crlf\n")
	snapshotTestGit(t, root, "config", "core.autocrlf", "true")
	tree := filepath.Join(t.TempDir(), "tree")
	snapshotTestGit(t, root, "worktree", "add", "--detach", "--no-checkout", tree, head)
	t.Setenv("GIT_ATTR_SOURCE", "unresolvable")
	if err := checkoutReviewTree(t.Context(), tree, head); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"nested/file.txt": "one\r\n", "plain": "two\n"} {
		if got, err := os.ReadFile(filepath.Join(tree, path)); err != nil || string(got) != want {
			t.Fatal(path, string(got), err)
		}
	}
	if paths, err := WorktreeDivergence(tree, head, nil); err != nil || len(paths) != 0 {
		t.Fatal(paths, err)
	}
	write(filepath.Join(tree, "nested/.gitattributes"), "*.txt eol=lf\n")
	write(filepath.Join(tree, "nested/file.txt"), "one\n")
	if err := os.Unsetenv("GIT_ATTR_SOURCE"); err != nil {
		t.Fatal(err)
	}
	snapshotTestGit(t, tree, "add", "nested/.gitattributes")
	write(filepath.Join(tree, "extra"), "untracked")
	paths, err := WorktreeDivergence(tree, head, nil)
	if err != nil || strings.Join(paths, ",") != "extra,nested/.gitattributes,nested/file.txt" {
		t.Fatal(paths, err)
	}
}
