package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSpecsWorktreePreviewsThenCreatesAndLists(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(filepath.Join(root, ".pose", "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	spec := "---\nslug: one\nstatus: draft\ncreated_at: 2026-12-02\n---\n\n# Spec\n"
	if err := os.WriteFile(filepath.Join(root, ".pose", "specs", "2026-12-02-one.md"), []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-qm", "init"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run := func(args ...string) (int, string) {
		var out, errOut bytes.Buffer
		code := cmdSpecsWorktree(root, args, &out, &errOut)
		return code, out.String() + errOut.String()
	}
	dir := specWorktreeDir(root, "one")
	if code, out := run("one"); code != 0 || !strings.Contains(out, "preview only") {
		t.Fatalf("preview %d: %s", code, out)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("a preview created the worktree: %v", err)
	}
	if code, out := run("one", "--apply"); code != 0 {
		t.Fatalf("apply %d: %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, ".pose", "specs", "2026-12-02-one.md")); err != nil {
		t.Fatalf("the worktree lacks the spec: %v", err)
	}
	if code, out := run("--list"); code != 0 || !strings.Contains(out, "one\t"+dir) {
		t.Fatalf("list %d: %s", code, out)
	}
	if code, _ := run("missing", "--apply"); code != 1 {
		t.Fatalf("an unknown spec was accepted")
	}
	exec.Command("git", "-C", root, "worktree", "remove", "--force", dir).Run()
}

func TestSpecsParallelPlanReadsTheSetting(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, slug := range []string{"a", "b"} {
		dir := filepath.Join(root, ".pose", "specs")
		os.MkdirAll(dir, 0o755)
		body := "---\nslug: " + slug + "\nstatus: draft\ncreated_at: 2026-12-02\ncomponents: " + slug + "\n---\n\n# Spec\n"
		os.WriteFile(filepath.Join(dir, "2026-12-02-"+slug+".md"), []byte(body), 0o644)
	}
	run := func(args ...string) (int, string) {
		var out, errOut bytes.Buffer
		code := cmdSpecsParallelPlan(root, args, &out, &errOut)
		return code, out.String() + errOut.String()
	}
	if code, out := run(); code != 0 || !strings.Contains(out, "2 batch(es), at most 1 at once (default)") {
		t.Fatalf("default %d: %s", code, out)
	}
	os.MkdirAll(filepath.Join(root, ".pose", "policy"), 0o755)
	os.WriteFile(filepath.Join(root, ".pose", "policy", "settings.json"), []byte(`{"schema_version":1,"values":{"work.max_parallel_specs":4}}`), 0o644)
	if code, out := run(); code != 0 || !strings.Contains(out, "batch 1: a, b") {
		t.Fatalf("setting %d: %s", code, out)
	}
	// R2: --max replaces the setting for this plan, which says so.
	if code, out := run("--max", "1", "--json"); code != 0 || !strings.Contains(out, `"max_parallel_specs": 1`) || !strings.Contains(out, `"--max"`) {
		t.Fatalf("flag %d: %s", code, out)
	}
	if code, _ := run("--max", "0"); code != 2 {
		t.Fatal("--max 0 accepted")
	}
}

// Batch review F6, F7, F8: a base that looks like an option is refused, a
// base that does not hold the spec is refused, and the list form takes
// nothing else.
func TestSpecsWorktreeValidatesItsBase(t *testing.T) {
	t.Parallel()
	root := newGitRepo(t)
	if out, err := exec.Command("git", "-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "base").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	dir := filepath.Join(root, ".pose", "specs")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "2026-12-02-a.md"), []byte("---\nslug: a\nstatus: draft\ncreated_at: 2026-12-02\n---\n\n# Spec\n"), 0o644)
	run := func(args ...string) (int, string) {
		var out, errOut bytes.Buffer
		code := cmdSpecsWorktree(root, args, &out, &errOut)
		return code, out.String() + errOut.String()
	}
	if code, out := run("a", "--base", "--orphan"); code == 0 || !strings.Contains(out, "not an option") {
		t.Fatalf("an option-like base was accepted: %d %s", code, out)
	}
	if code, out := run("a"); code == 0 || !strings.Contains(out, "does not hold the spec") {
		t.Fatalf("a base without the uncommitted spec was accepted: %d %s", code, out)
	}
	if code, out := run("--list", "--apply"); code != 2 {
		t.Fatalf("the list form took --apply: %d %s", code, out)
	}
}

// Batch review round 3 of pose-parallel-spec-execution: a base whose file at
// the spec's path is another spec does not hold it (F3), and a destination
// reached through a link is refused (F4).
func TestSpecsWorktreeChecksTheSpecIdentityAndItsDestination(t *testing.T) {
	t.Parallel()
	root := filepath.Join(t.TempDir(), "proj")
	specPath := filepath.Join(root, ".pose", "specs", "2026-12-02-one.md")
	os.MkdirAll(filepath.Dir(specPath), 0o755)
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	os.WriteFile(specPath, []byte("---\nslug: other\nstatus: draft\ncreated_at: 2026-12-02\n---\n\n# Spec\n"), 0o644)
	git("init", "-q")
	git("add", "-A")
	git("commit", "-qm", "another spec at the path")
	os.WriteFile(specPath, []byte("---\nslug: one\nstatus: draft\ncreated_at: 2026-12-02\n---\n\n# Spec\n"), 0o644)
	run := func(args ...string) (int, string) {
		var out, errOut bytes.Buffer
		code := cmdSpecsWorktree(root, args, &out, &errOut)
		return code, out.String() + errOut.String()
	}
	if code, out := run("one"); code == 0 || !strings.Contains(out, "does not hold the spec") {
		t.Fatalf("a base holding another spec at the path was accepted: %d %s", code, out)
	}
	git("add", "-A")
	git("commit", "-qm", "the spec")
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Dir(specWorktreeDir(root, "one"))); err != nil {
		t.Fatal(err)
	}
	if code, out := run("one", "--apply"); code == 0 || !strings.Contains(out, "not a plain directory") {
		t.Fatalf("a destination through a link was accepted: %d %s", code, out)
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Fatalf("the worktree was created through the link: %v", entries)
	}
}

// Batch review round 6, F4: a linked worktree of the project puts spec
// worktrees where the main worktree does.
func TestSpecWorktreeDirIsStableAcrossLinkedCheckouts(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	main := filepath.Join(base, "proj")
	os.MkdirAll(main, 0o755)
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.email=a@b", "-c", "user.name=a", "commit", "-q", "--allow-empty", "-m", "x"}, {"worktree", "add", "-q", filepath.Join(base, "linked")}} {
		if out, err := exec.Command("git", append([]string{"-C", main}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if a, b := specWorktreeDir(main, "s"), specWorktreeDir(filepath.Join(base, "linked"), "s"); a != b {
		t.Fatalf("the linked checkout puts spec worktrees at %s, the main one at %s", b, a)
	}
}

// Batch review round 7, N3: a tracked symlink whose target text looks like a
// spec's frontmatter does not hold the spec.
func TestCommitHoldsSpecRefusesATrackedSymlink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=a@b", "-c", "user.name=a"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q")
	os.MkdirAll(filepath.Join(dir, ".pose", "specs"), 0o755)
	if err := os.Symlink("---\nslug: s\n---\n", filepath.Join(dir, ".pose", "specs", "s.md")); err != nil {
		t.Skip(err)
	}
	os.WriteFile(filepath.Join(dir, ".pose", "specs", "real.md"), []byte("---\nslug: real\n---\n# Real\n"), 0o644)
	run("add", "-A")
	run("commit", "-q", "-m", "x")
	if commitHoldsSpec(dir, "HEAD", ".pose/specs/s.md", "s") {
		t.Fatal("a tracked symlink held the spec")
	}
	if !commitHoldsSpec(dir, "HEAD", ".pose/specs/real.md", "real") {
		t.Fatal("a regular spec file did not hold the spec")
	}
}

// Batch review round 8: a spec whose slug its file name gives holds at a base
// (N44), and a repository whose Git directory lives elsewhere still puts spec
// worktrees beside its main worktree (N43).
func TestSpecBaseByFileNameAndSeparateGitDir(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	main := filepath.Join(base, "proj")
	gitDir := filepath.Join(base, "store.git")
	run := func(dir string, args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=a@b", "-c", "user.name=a"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	os.MkdirAll(main, 0o755)
	run(main, "init", "-q", "--separate-git-dir", gitDir)
	os.MkdirAll(filepath.Join(main, ".pose", "specs"), 0o755)
	os.WriteFile(filepath.Join(main, ".pose", "specs", "2026-01-01-named.md"), []byte("---\nstatus: draft\n---\n# Named by its file\n"), 0o644)
	run(main, "add", "-A")
	run(main, "commit", "-q", "-m", "x")
	if !commitHoldsSpec(main, "HEAD", ".pose/specs/2026-01-01-named.md", "named") {
		t.Fatal("a spec named by its file did not hold at the base")
	}
	run(main, "worktree", "add", "-q", filepath.Join(base, "linked"))
	if a, b := specWorktreeDir(main, "s"), specWorktreeDir(filepath.Join(base, "linked"), "s"); a != b || filepath.Dir(a) != filepath.Join(base, "store-wt") {
		t.Fatalf("spec worktrees go to %s from the main worktree and %s from a linked one", a, b)
	}
}
