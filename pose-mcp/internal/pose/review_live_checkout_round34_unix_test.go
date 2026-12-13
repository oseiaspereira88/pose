//go:build unix

package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 34, Nested8: an edit a grandchild hides as assume-unchanged
// is not seen by the child's status, which shows the grandchild only by its
// gitlink: the nested pins are verified all the way down.
func TestAGrandchildHiddenEditIsSeen(t *testing.T) {
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "-c", "protocol.file.allow=always"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	leaf := t.TempDir()
	git(leaf, "init", "-q")
	os.WriteFile(filepath.Join(leaf, "x.go"), []byte("package x\n"), 0o644)
	git(leaf, "add", "-A")
	git(leaf, "commit", "-q", "-m", "leaf")
	mid := t.TempDir()
	git(mid, "init", "-q")
	git(mid, "submodule", "add", "-q", leaf, "leaf")
	git(mid, "commit", "-q", "-m", "mid")
	root := t.TempDir()
	git(root, "init", "-q")
	git(root, "submodule", "add", "-q", mid, "vendor/mid")
	git(root, "submodule", "update", "-q", "--init", "--recursive")
	git(root, "commit", "-q", "-m", "pin")
	head := git(root, "rev-parse", "HEAD")
	entries := []ReviewBundleSubjectEntry{{Path: "vendor/mid", Action: "added", Class: "submodule"}}
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, entries); got != "" {
		t.Fatalf("a clean nested submodule differs: %s", got)
	}
	grand := filepath.Join(root, "vendor", "mid", "leaf")
	git(grand, "update-index", "--assume-unchanged", "x.go")
	os.WriteFile(filepath.Join(grand, "x.go"), []byte("package x\n// hidden\n"), 0o644)
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, entries); !strings.Contains(got, "vendor/mid/leaf") || !strings.Contains(got, "assume-unchanged") {
		t.Fatalf("Nested8: a grandchild's hidden edit carried: %q", got)
	}
}
