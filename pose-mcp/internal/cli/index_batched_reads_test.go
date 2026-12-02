package cli

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// batchedFixture builds a history with a root commit, a binary file, a
// rename, a deletion, a merge and a file whose content looks like a commit
// header, and returns its commits oldest first.
func batchedFixture(t *testing.T) (string, []string) {
	t.Helper()
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write("a.txt", []byte("one\n"))
	git("add", "-A")
	git("commit", "-qm", "root")
	write("bin.dat", []byte{0, 1, 2, 0, 255, 0, 'x'})
	write("look.txt", []byte("POSE-COMMIT 0123456789abcdef0123456789abcdef01234567\n"))
	git("add", "-A")
	git("commit", "-qm", "binary")
	if err := os.MkdirAll(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	git("mv", "a.txt", "dir/b.txt")
	git("commit", "-qm", "rename")
	git("checkout", "-qb", "side")
	write("side.txt", []byte("side\n"))
	git("add", "-A")
	git("commit", "-qm", "side")
	git("checkout", "-q", "main")
	git("rm", "-q", "look.txt")
	git("commit", "-qm", "delete")
	git("merge", "-q", "--no-ff", "-m", "merge", "side")
	return root, strings.Fields(git("rev-list", "--reverse", "HEAD"))
}

// Spec pose-index-batches-trailer-commit-reads R1: each commit's batched
// patch and name-status equal its own read.
func TestBatchedCommitReadsEqualTheReadsOneAtATime(t *testing.T) {
	root, commits := batchedFixture(t)
	stream := func(limit int, sink io.Writer, args ...string) error {
		out, err := gitOutputBounded(root, limit, args...)
		if err != nil {
			return err
		}
		_, err = sink.Write(out)
		return err
	}
	patches := batchedCommitPatches(func(limit int, sink io.Writer, args ...string) error { return stream(limit, sink, args...) }, commits)
	lists := batchedCommitNameStatus(batchedGitOutputFor(nil, root), commits)
	if len(patches) != len(commits) || len(lists) != len(commits) {
		t.Fatalf("batched %d patches and %d lists for %d commits", len(patches), len(lists), len(commits))
	}
	for _, sha := range commits {
		one, err := gitOutputBounded(root, 1<<20, "show", "--binary", "--no-ext-diff", "--format=", sha, "--")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(patches[sha], one) {
			t.Fatalf("patch of %s differs:\n%q\n%q", sha, patches[sha], one)
		}
		ns, err := gitOutputBounded(root, 1<<20, "diff-tree", "--root", "--no-commit-id", "--name-status", "-z", "-M", "-r", sha, "--")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(lists[sha], ns) {
			t.Fatalf("name-status of %s differs:\n%q\n%q", sha, lists[sha], ns)
		}
	}
}

// A chunk that does not split into the requested commits in order is refused,
// so the caller reads those commits one at a time.
func TestBatchedSplitsRefuseAnythingButTheRequestedOrder(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	raw := []byte("\x00POSE-COMMIT " + a + "\x00\n\nx\n\x00POSE-COMMIT " + b + "\x00\n\ny\n")
	if _, err := splitBatchedPatches(raw, []string{a, b}); err != nil {
		t.Fatal(err)
	}
	for _, chunk := range [][]string{{b, a}, {a}, {a, b, b}} {
		if _, err := splitBatchedPatches(raw, chunk); err == nil {
			t.Fatalf("chunk %v accepted", chunk)
		}
	}
	if _, err := splitBatchedPatches([]byte("\x00POSE-COMMIT "+a+"\x00x"), []string{a}); err == nil {
		t.Fatal("a body without the separator was accepted")
	}
	ns := []byte("POSE-COMMIT " + a + "\x00\nM\x00f\x00POSE-COMMIT " + b + "\x00\nR100\x00old\x00new\x00")
	split, err := splitBatchedNameStatus(ns, []string{a, b})
	if err != nil || string(split[a]) != "M\x00f\x00" || string(split[b]) != "R100\x00old\x00new\x00" {
		t.Fatalf("%q %v", split, err)
	}
	if _, err := splitBatchedNameStatus([]byte("POSE-COMMIT "+a+"\x00\nZ\x00f\x00"), []string{a}); err == nil {
		t.Fatal("an unknown status was accepted")
	}
}
