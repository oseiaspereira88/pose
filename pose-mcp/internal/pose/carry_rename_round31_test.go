package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 31, Rename: a carried proof with a retained rename verifies
// its old side by OldPath, which a rename sets and Path leaves empty.
func TestARetainedRenameIsVerifiedByItsOldPath(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	os.MkdirAll(filepath.Join(root, "a"), 0o755)
	os.WriteFile(filepath.Join(root, "a/src.go"), []byte("package a\n"), 0o644)
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	git("mv", "a/src.go", "a/dst.go")
	git("commit", "-q", "-m", "rename")
	renamed := git("rev-parse", "HEAD")
	entry := ReviewBundleSubjectEntry{Action: "renamed", OldPath: "a/src.go", NewPath: "a/dst.go", Digest: digestBytes([]byte("package a\n"))}
	bundle := ReviewBundle{Payload: ReviewBundlePayload{Subject: ReviewBundleSubject{Entries: []ReviewBundleSubjectEntry{entry}}}}
	if err := verifyBundleAtCommit(root, bundle, renamed); err != nil {
		t.Fatalf("Rename: the retained rename was refused: %v", err)
	}
	// The old side back at a later commit is a conflict.
	os.WriteFile(filepath.Join(root, "a/src.go"), []byte("package a\n"), 0o644)
	git("add", "-A")
	git("commit", "-q", "-m", "restore")
	if err := verifyBundleAtCommit(root, bundle, git("rev-parse", "HEAD")); err == nil || !strings.Contains(err.Error(), "still exists") {
		t.Fatalf("Rename: a restored old side passed: %v", err)
	}
}
