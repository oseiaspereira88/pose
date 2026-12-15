package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Batch round 44, relocation Literal23: a name that reads as pathspec
// magic, such as ":README.md", is looked up literally in HEAD, never as
// README.md.
func TestACommittedPathIsLookedUpLiterally(t *testing.T) {
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q")
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("readme\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "README.md")
	run("commit", "-qm", "base")
	if _, ok := committedBlobDigest(root, "README.md"); !ok {
		t.Fatal("fixture: README.md is not read from HEAD")
	}
	if _, ok := committedBlobDigest(root, ":README.md"); ok {
		t.Fatal("Literal23: :README.md was read as README.md")
	}
	if problem := committedDestinationProblem(root, RelocationEntry{To: ":README.md"}); problem == "" {
		t.Fatal("Literal23: :README.md was taken as committed")
	}
}

// Batch round 45, relocation Prefix24: a project rooted in a subdirectory
// of its repository looks a path up relative to that root, as the path is
// written: go.mod of pose-mcp is found, never compared with pose-mcp/go.mod.
func TestACommittedPathIsReadFromTheProjectRoot(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q")
	root := filepath.Join(repo, "pose-mcp")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "-A")
	run("commit", "-qm", "base")
	if _, ok := committedBlobDigest(root, "go.mod"); !ok {
		t.Fatal("Prefix24: go.mod of a project in a subdirectory was not found in HEAD")
	}
	if _, ok := committedBlobDigest(root, ":go.mod"); ok {
		t.Fatal("Prefix24: the literal lookup was lost")
	}
}
