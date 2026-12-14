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
