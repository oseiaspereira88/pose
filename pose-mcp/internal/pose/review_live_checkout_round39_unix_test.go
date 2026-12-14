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

// Batch round 39, approval Ancestor13 and Parent13: a removal's absence is
// proven through real directories only; a directory above it that is gone
// proves it, and one that is a link to elsewhere proves nothing.
func TestARemovalIsProvenAbsentThroughRealDirectories(t *testing.T) {
	git := round36Git(t)
	root := t.TempDir()
	git(root, "init", "-q")
	os.WriteFile(filepath.Join(root, "a.txt"), []byte("a\n"), 0o644)
	git(root, "add", "-A")
	git(root, "commit", "-q", "-m", "base")
	head := git(root, "rev-parse", "HEAD")
	removed := []ReviewBundleSubjectEntry{{Path: "gone/x.go", Action: "removed", Class: "file"}}
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, removed); got != "" {
		t.Fatalf("Parent13: a removal under a gone directory did not carry: %q", got)
	}
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "x.go"), []byte("x"), 0o644)
	os.Symlink(outside, filepath.Join(root, "gone"))
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, removed); !strings.Contains(got, "cannot be proven") {
		t.Fatalf("Ancestor13: a removal read through a link carried: %q", got)
	}
	os.Remove(filepath.Join(outside, "x.go"))
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, removed); !strings.Contains(got, "cannot be proven") {
		t.Fatalf("Ancestor13: an outside file's absence decided a removal: %q", got)
	}
	added := []ReviewBundleSubjectEntry{{Path: "later/y.go", Action: "created", Class: "file"}}
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, added); got != "" {
		t.Fatalf("Parent13: a path the commit lacks under a gone directory did not carry: %q", got)
	}
	os.Symlink(t.TempDir(), filepath.Join(root, "later"))
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, added); !strings.Contains(got, "not proven absent") {
		t.Fatalf("Ancestor13: a path the commit lacks, read through a link, carried: %q", got)
	}
}
