//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 40, approval Literal14: a removed path is read literally, in
// both checkout states: :old.go is that file, never the pathspec magic
// that would read old.go.
func TestARemovedPathIsReadLiterally(t *testing.T) {
	git := round36Git(t)
	root := t.TempDir()
	git(root, "init", "-q")
	os.WriteFile(filepath.Join(root, ":old.go"), []byte("package old\n"), 0o644)
	os.WriteFile(filepath.Join(root, "new.go"), []byte("package old\n"), 0o644)
	git(root, "add", "-A")
	git(root, "commit", "-q", "-m", "restore :old.go")
	head := git(root, "rev-parse", "HEAD")
	removed := []ReviewBundleSubjectEntry{{Path: ":old.go", Action: "removed", Class: "file"}}
	renamed := []ReviewBundleSubjectEntry{{Path: "new.go", OldPath: ":old.go", NewPath: "new.go", Action: "renamed", Class: "file"}}

	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, removed); !strings.Contains(got, "it is there") {
		t.Fatalf("Literal14: a removal the checkout still holds carried: %q", got)
	}
	os.Remove(filepath.Join(root, ":old.go"))
	for _, entries := range [][]ReviewBundleSubjectEntry{removed, renamed} {
		if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, entries); !strings.Contains(got, "the commit records it") {
			t.Fatalf("Literal14: a removal only the checkout shows carried: %q", got)
		}
		if got := sourceMaterializationDiffers(root, head, entries); !strings.Contains(got, "the commit records it") {
			t.Fatalf("Literal14: the sealed commit's record of :old.go was not read: %q", got)
		}
	}
}
