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

// Batch round 31, N8: a split spec's claims and log go to the section files
// that hold them, which the commit stages; the directory is never read as a
// file.
func TestPoseCommitEditsASplitSpecsSections(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	dir := filepath.Join(root, ".pose/specs/2026-12-01-delta")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "intent.md"), []byte("# Spec: delta\n\nIntent.\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "tasks.md"), []byte("### Artifacts\n- modified: lib/a.go\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "final-report.md"), []byte("## Final Report\n\nNone yet.\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "STATUS.md"), []byte("in-progress\n"), 0o644)
	git("add", "-A")
	git("commit", "-q", "-m", "shape", "-m", "POSE-Spec: delta")
	os.WriteFile(filepath.Join(root, "lib/new.go"), []byte("package lib\n"), 0o644)
	var code int
	var said string
	inDir(t, root, func() {
		code, said = runPose(t, root, "commit", "--spec", "delta", "-m", "feat: new", "--log", "added new", "lib/new.go")
	})
	if code != 0 {
		t.Fatalf("N8: a split spec was refused: %d %s", code, said)
	}
	tasks, _ := os.ReadFile(filepath.Join(dir, "tasks.md"))
	report, _ := os.ReadFile(filepath.Join(dir, "final-report.md"))
	if !strings.Contains(string(tasks), "- created: lib/new.go\n") || !strings.Contains(string(report), "### Execution log\n- ") {
		t.Fatalf("N8: tasks %q, report %q", tasks, report)
	}
	out, _ := exec.Command("git", "-C", root, "show", "--name-only", "--format=", "HEAD").Output()
	for _, want := range []string{"lib/new.go", ".pose/specs/2026-12-01-delta/tasks.md", ".pose/specs/2026-12-01-delta/final-report.md"} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("N8: the commit lacks %s: %q", want, out)
		}
	}
	if st, _ := exec.Command("git", "-C", root, "status", "--porcelain").Output(); len(st) != 0 {
		t.Fatalf("N8: the commit left changes: %q", st)
	}
}
