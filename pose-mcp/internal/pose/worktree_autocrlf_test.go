package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
