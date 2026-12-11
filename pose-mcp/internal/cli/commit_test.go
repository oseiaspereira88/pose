package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Spec pose-operator-scripts-become-verbs R2: pose commit commits only the
// paths and the spec, with one contiguous trailer block, declares the paths
// the spec did not name, adds the log entry, and refuses a closed spec.
func TestPoseCommitUnderASpec(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	os.WriteFile(filepath.Join(root, "lib/a.go"), []byte("package lib // edit\n"), 0o644)
	os.WriteFile(filepath.Join(root, "lib/new.go"), []byte("package lib\n"), 0o644)
	os.WriteFile(filepath.Join(root, "lib/other.go"), []byte("package lib // not committed\n"), 0o644)
	// A change already staged for something else stays out of the commit.
	os.WriteFile(filepath.Join(root, "lib/old.go"), []byte("package lib // staged elsewhere\n"), 0o644)
	git("add", "lib/old.go")
	var code int
	var out string
	inDir(t, root, func() {
		code, out = runPose(t, root, "commit", "--spec", "alpha", "-m", "feat: the reader", "--log", "the reader streams", "--trailer", "Co-Authored-By: X <x@example.invalid>", "lib/a.go", "lib/new.go")
	})
	if code != 0 || !strings.Contains(out, "commit=") {
		t.Fatalf("commit: %d %s", code, out)
	}
	msg, _ := exec.Command("git", "-C", root, "log", "-1", "--format=%B").Output()
	if !strings.HasSuffix(strings.TrimSpace(string(msg)), "feat: the reader\n\nPOSE-Spec: alpha\nCo-Authored-By: X <x@example.invalid>") {
		t.Fatalf("the trailer block: %q", msg)
	}
	trailers, _ := exec.Command("git", "-C", root, "log", "-1", "--format=%(trailers:key=POSE-Spec,valueonly)").Output()
	if strings.TrimSpace(string(trailers)) != "alpha" {
		t.Fatalf("git does not read the trailer: %q", trailers)
	}
	files, _ := exec.Command("git", "-C", root, "show", "--name-only", "--format=", "HEAD").Output()
	if strings.Join(strings.Fields(string(files)), ",") != ".pose/specs/alpha.md,lib/a.go,lib/new.go" {
		t.Fatalf("the commit holds %q", files)
	}
	spec, _ := os.ReadFile(filepath.Join(root, ".pose/specs/alpha.md"))
	if !strings.Contains(string(spec), "- modified: lib/a.go\n- created: lib/new.go\n") || strings.Count(string(spec), "lib/a.go") != 1 {
		t.Fatalf("the claims: %s", spec)
	}
	if !strings.Contains(string(spec), "### Execution log\n- ") || !strings.Contains(string(spec), ": the reader streams\n") {
		t.Fatalf("the log: %s", spec)
	}
	if status, _ := exec.Command("git", "-C", root, "status", "--porcelain").Output(); !strings.Contains(string(status), "lib/other.go") || !strings.Contains(string(status), "M  lib/old.go") {
		t.Fatalf("an unnamed path was committed: %s", status)
	}
	inDir(t, root, func() {
		code, out = runPose(t, root, "commit", "--spec", "gamma", "-m", "late", "lib/old.go")
	})
	if code == 0 || !strings.Contains(out, "closed") {
		t.Fatalf("a closed spec was committed: %d %s", code, out)
	}
	for _, bad := range [][]string{{"--spec", "alpha", "-m", "x", "--trailer", "POSE-Spec: other", "lib/other.go"}, {"--spec", "alpha", "-m", "x", "--trailer", "a\nb: c", "lib/other.go"}, {"--spec", "alpha", "-m", "x", "../outside"}} {
		inDir(t, root, func() { code, out = runPose(t, root, append([]string{"commit"}, bad...)...) })
		if code == 0 {
			t.Fatalf("%v was accepted: %s", bad, out)
		}
	}
}
