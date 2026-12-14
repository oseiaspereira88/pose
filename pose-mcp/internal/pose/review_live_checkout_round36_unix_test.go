//go:build unix

package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func round36Git(t *testing.T) func(dir string, args ...string) string {
	return func(dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "-c", "protocol.file.allow=always"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
}

// Batch round 36, approval N1: a line made CRLF in a pinned child whose
// attributes say text eol=lf leaves status clean, modes and flags equal,
// but its bytes are not what the pin writes.
func TestAChildsCRLFLineIsADifferingCheckout(t *testing.T) {
	git := round36Git(t)
	sub := t.TempDir()
	git(sub, "init", "-q")
	os.WriteFile(filepath.Join(sub, ".gitattributes"), []byte("*.txt text eol=lf\n"), 0o644)
	os.WriteFile(filepath.Join(sub, "a.txt"), []byte("one\ntwo\n"), 0o644)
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
	child := filepath.Join(root, "vendor", "lib")
	os.WriteFile(filepath.Join(child, "a.txt"), []byte("one\r\ntwo\n"), 0o644)
	// Staged, the file cleans back to the pinned blob: the index is
	// refreshed and status is clean.
	git(child, "-c", "core.safecrlf=false", "add", "a.txt")
	if status := git(child, "status", "--porcelain"); status != "" {
		t.Skipf("fixture: this Git reports the CRLF line (%q)", status)
	}
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, entries); !strings.Contains(got, "a.txt") {
		t.Fatalf("N1: a CRLF line in a pinned child carried: %q", got)
	}
}

// Batch round 36, approval N2: a path HEAD does not record, recreated under
// an ignore rule, is not proven absent and carries nothing.
func TestAnIgnoredRecreationIsNotProvenAbsent(t *testing.T) {
	git := round36Git(t)
	root := t.TempDir()
	git(root, "init", "-q")
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte("beta.txt\n"), 0o644)
	os.WriteFile(filepath.Join(root, "keep.txt"), []byte("k\n"), 0o644)
	git(root, "add", "-A")
	git(root, "commit", "-q", "-m", "base")
	head := git(root, "rev-parse", "HEAD")
	entries := []ReviewBundleSubjectEntry{{Path: "beta.txt", Action: "modified", Class: "file"}}
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, entries); got != "" {
		t.Fatalf("an absent path differs: %s", got)
	}
	os.WriteFile(filepath.Join(root, "beta.txt"), []byte("uncommitted\n"), 0o644)
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, entries); !strings.Contains(got, "beta.txt") {
		t.Fatalf("N2: an ignored recreation carried: %q", got)
	}
}

// Batch round 37, approval Link11: a committed link in the subject carries
// nothing, whatever its target holds.
func TestACommittedLinkDoesNotCarry(t *testing.T) {
	git := round36Git(t)
	root := t.TempDir()
	git(root, "init", "-q")
	os.WriteFile(filepath.Join(root, ".gitignore"), []byte("target.txt\n"), 0o644)
	os.WriteFile(filepath.Join(root, "target.txt"), []byte("ignored\n"), 0o644)
	if err := os.Symlink("target.txt", filepath.Join(root, "beta.txt")); err != nil {
		t.Fatal(err)
	}
	git(root, "add", "-A")
	git(root, "commit", "-q", "-m", "link")
	head := git(root, "rev-parse", "HEAD")
	entries := []ReviewBundleSubjectEntry{{Path: "beta.txt", Action: "modified", Class: "file"}}
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, entries); !strings.Contains(got, "link") {
		t.Fatalf("Link11: a committed link carried: %q", got)
	}
}

// Batch round 38, approval Absent12, OldPin12 and Pin12: a sealed removal
// whose path cannot be inspected, the old path of a renamed submodule
// recreated, and a submodule path that is a link all carry nothing.
func TestTheLiveCarryHoldsAbsencesAndSubmodulePaths(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a directory without permission")
	}
	git := round36Git(t)
	child := t.TempDir()
	git(child, "init", "-q")
	os.WriteFile(filepath.Join(child, "c.txt"), []byte("c\n"), 0o644)
	git(child, "add", "-A")
	git(child, "commit", "-q", "-m", "child")
	pin := git(child, "rev-parse", "HEAD")
	root := t.TempDir()
	git(root, "init", "-q")
	os.WriteFile(filepath.Join(root, "a.txt"), []byte("a\n"), 0o644)
	git(root, "add", "-A")
	git(root, "update-index", "--add", "--cacheinfo", "160000,"+pin+",sub")
	git(root, "commit", "-q", "-m", "parent")
	head := git(root, "rev-parse", "HEAD")

	locked := filepath.Join(root, "locked")
	os.Mkdir(locked, 0o700)
	os.Chmod(locked, 0)
	defer os.Chmod(locked, 0o700)
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, []ReviewBundleSubjectEntry{{Path: "locked/x.txt", Action: "removed", Class: "file"}}); !strings.Contains(got, "cannot be proven") {
		t.Fatalf("Absent12: an uninspectable removal carried: %q", got)
	}
	os.Chmod(locked, 0o700)

	os.MkdirAll(filepath.Join(root, "oldsub"), 0o755)
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, []ReviewBundleSubjectEntry{{Path: "sub", OldPath: "oldsub", Action: "renamed", Class: "submodule"}}); !strings.Contains(got, "oldsub") {
		t.Fatalf("OldPin12: a recreated old submodule path carried: %q", got)
	}
	os.Remove(filepath.Join(root, "oldsub"))

	if err := os.Symlink(child, filepath.Join(root, "sub")); err != nil {
		t.Fatal(err)
	}
	if got := liveCheckoutDiffersFromHead(NativeFiles(), root, head, []ReviewBundleSubjectEntry{{Path: "sub", Action: "modified", Class: "submodule"}}); !strings.Contains(got, "not a directory of its own") {
		t.Fatalf("Pin12: a linked submodule checkout carried: %q", got)
	}
}
