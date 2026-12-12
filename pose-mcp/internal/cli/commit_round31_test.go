package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 31, N17: an empty execution log followed at once by another
// heading takes the entry inside itself.
func TestAnEmptyExecutionLogTakesTheEntry(t *testing.T) {
	got := appendExecutionLog("# Spec\n\n### Execution log\n### Notes\nprose\n", "2026-12-12: did it")
	want := "# Spec\n\n### Execution log\n- 2026-12-12: did it\n\n### Notes\nprose\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// Batch round 31, N20: pose fixes commit takes a path after -- even when it
// starts with a dash, as pose commit does.
func TestAFixLaneCommitTakesTheEndOfOptions(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	git("remote", "add", "origin", remote)
	git("push", "-q", "origin", "main")
	var lines publishLines
	if code := fixesStart(root, "fixes", "origin", &lines); code != 0 {
		t.Fatalf("start: %v", lines.lines)
	}
	lane := fixesLanePath(root, "fixes")
	os.WriteFile(filepath.Join(lane, "-file"), []byte("dash\n"), 0o644)
	var cl captureLines
	if code := fixesCommit(lane, []string{"--spec", "alpha", "-m", "fix: dash", "--", "-file"}, &cl, os.Stderr); code != 0 {
		t.Fatalf("N20: a path after -- was refused: %v", cl.lines)
	}
	if out, _ := exec.Command("git", "-C", lane, "show", "--name-only", "--format=", "HEAD").Output(); !strings.Contains(string(out), "-file") {
		t.Fatalf("N20: the dash path was not committed: %q", out)
	}
}
