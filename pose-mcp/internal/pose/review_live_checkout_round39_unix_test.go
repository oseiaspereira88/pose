//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 39, approval Gone13: a removal the bundle sealed holds only
// when both the checkout and the commit compared lack the path; deleting it
// from the checkout alone carries nothing.
func TestASealedRemovalNeedsTheCommitToLackItToo(t *testing.T) {
	git := round36Git(t)
	root := t.TempDir()
	git(root, "init", "-q")
	os.WriteFile(filepath.Join(root, "old.go"), []byte("package old\n"), 0o644)
	git(root, "add", "-A")
	git(root, "commit", "-q", "-m", "restore old")
	head := git(root, "rev-parse", "HEAD")
	entries := []ReviewBundleSubjectEntry{{Path: "new.go", OldPath: "old.go", NewPath: "new.go", Action: "renamed", Class: "file"}}
	removed := []ReviewBundleSubjectEntry{{Path: "old.go", Action: "removed", Class: "file"}}

	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, removed); !strings.Contains(got, "it is there") {
		t.Fatalf("Gone13: a removal the checkout still holds carried: %q", got)
	}
	os.Remove(filepath.Join(root, "old.go"))
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, removed); !strings.Contains(got, "the commit records it") {
		t.Fatalf("Gone13: a removal only the checkout shows carried: %q", got)
	}
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, entries); !strings.Contains(got, "the commit records it") {
		t.Fatalf("Gone13: a rename's old side only the checkout lacks carried: %q", got)
	}
	if got := sourceMaterializationDiffers(root, head, removed); !strings.Contains(got, "the commit records it") {
		t.Fatalf("Gone13: the sealed commit's record of a removed path was not read: %q", got)
	}
}
