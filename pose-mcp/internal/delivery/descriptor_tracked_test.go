package delivery_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/harne8/pose-mcp/internal/delivery"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 24 of pose-patch-rendering-full-index, N3: a failed probe is
// not evidence that no descriptor was published; only a listing without it,
// or an unborn HEAD, is.
func TestADescriptorProbeFailureIsNotAbsence(t *testing.T) {
	git := func(dir string, args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=f", "GIT_AUTHOR_EMAIL=f@x", "GIT_COMMITTER_NAME=f", "GIT_COMMITTER_EMAIL=f@x")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	files := posemodel.NativeFiles()
	const path = ".pose/indexes/generation.json"
	if tracked, err := delivery.DescriptorTrackedAtHead(repository(files, t.TempDir()), path); tracked || err != nil {
		t.Fatalf("a root in no repository is not confirmed absence: %v %v", tracked, err)
	}
	root := t.TempDir()
	git(root, "init", "-q")
	if tracked, err := delivery.DescriptorTrackedAtHead(repository(files, root), path); tracked || err != nil {
		t.Fatalf("an unborn HEAD is not confirmed absence: %v %v", tracked, err)
	}
	os.WriteFile(filepath.Join(root, "f"), []byte("x"), 0o644)
	git(root, "add", "f")
	git(root, "commit", "-q", "-m", "one")
	if tracked, err := delivery.DescriptorTrackedAtHead(repository(files, root), path); tracked || err != nil {
		t.Fatalf("an untracked descriptor is not confirmed absence: %v %v", tracked, err)
	}
	os.MkdirAll(filepath.Join(root, ".pose/indexes"), 0o755)
	os.WriteFile(filepath.Join(root, path), []byte("{}"), 0o644)
	git(root, "add", path)
	git(root, "commit", "-q", "-m", "two")
	if tracked, err := delivery.DescriptorTrackedAtHead(repository(files, root), path); !tracked || err != nil {
		t.Fatalf("a tracked descriptor was not found: %v %v", tracked, err)
	}
	// HEAD names a commit whose objects cannot be read: the probe fails,
	// and that is no answer.
	head, _ := exec.Command("git", "-C", root, "symbolic-ref", "HEAD").Output()
	ref := filepath.Join(root, ".git", string(head[:len(head)-1]))
	os.WriteFile(ref, []byte("1111111111111111111111111111111111111111\n"), 0o644)
	if tracked, err := delivery.DescriptorTrackedAtHead(repository(files, root), path); tracked || err == nil {
		t.Fatalf("a failed probe read as absence: %v %v", tracked, err)
	}
	os.Remove(filepath.Join(root, path))
	if sets, err := delivery.PublishedChangeSets(repository(files, root)); err == nil {
		t.Fatalf("an unestablished publication read as none: %v", sets)
	}
}
