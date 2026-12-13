package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 31, Live: a carried approval's live checkout check reads a
// submodule's own checkout: it must be the commit HEAD pins, with no change
// of its own.
func TestALiveCheckoutCheckReadsSubmodules(t *testing.T) {
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "-c", "protocol.file.allow=always"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	sub := t.TempDir()
	git(sub, "init", "-q")
	os.WriteFile(filepath.Join(sub, "lib.go"), []byte("package lib\n"), 0o644)
	git(sub, "add", "-A")
	git(sub, "commit", "-q", "-m", "lib")
	root := t.TempDir()
	git(root, "init", "-q")
	git(root, "submodule", "add", "-q", sub, "vendor/lib")
	git(root, "commit", "-q", "-m", "pin")
	head := git(root, "rev-parse", "HEAD")
	entries := []ReviewBundleSubjectEntry{{Path: "vendor/lib", Action: "added", Class: "submodule"}}
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, entries); got != "" {
		t.Fatalf("a clean submodule differs: %s", got)
	}
	os.WriteFile(filepath.Join(root, "vendor", "lib", "lib.go"), []byte("package lib\n// edited\n"), 0o644)
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, entries); !strings.Contains(got, "changes of its own") {
		t.Fatalf("Live: an edit inside a submodule hid behind the carry: %q", got)
	}
	git(filepath.Join(root, "vendor", "lib"), "commit", "-qam", "moved")
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, entries); !strings.Contains(got, "not the commit HEAD pins") {
		t.Fatalf("Live: a submodule at another commit hid behind the carry: %q", got)
	}
}
