//go:build unix

package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 33, Child7: a chmod of a tracked file in a child that sets
// core.fileMode=false is still a change of its own.
func TestAChildModeChangeIsSeenWhateverItsFileMode(t *testing.T) {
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
	os.WriteFile(filepath.Join(sub, "run.sh"), []byte("echo\n"), 0o644)
	git(sub, "add", "-A")
	git(sub, "commit", "-q", "-m", "lib")
	root := t.TempDir()
	git(root, "init", "-q")
	git(root, "submodule", "add", "-q", sub, "vendor/lib")
	git(root, "commit", "-q", "-m", "pin")
	head := git(root, "rev-parse", "HEAD")
	child := filepath.Join(root, "vendor", "lib")
	git(child, "config", "core.fileMode", "false")
	entries := []ReviewBundleSubjectEntry{{Path: "vendor/lib", Action: "added", Class: "submodule"}}
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, entries); got != "" {
		t.Fatalf("a clean submodule differs: %s", got)
	}
	if err := os.Chmod(filepath.Join(child, "run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, entries); !strings.Contains(got, "changes of its own") {
		t.Fatalf("Child7: a mode change hid behind core.fileMode=false: %q", got)
	}
}
