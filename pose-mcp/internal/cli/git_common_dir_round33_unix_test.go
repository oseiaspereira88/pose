//go:build unix

package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A separate Git directory whose name ends in a space is its own: the
// validation cache and the batch records stay in it, not in a sibling with
// the trimmed name (batch round 33, Common5).
func TestACommonDirectoryEndingInASpaceIsKept(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	work := filepath.Join(base, "work")
	gitDir := filepath.Join(base, "repo.git ")
	if out, err := exec.Command("git", "init", "-q", "--separate-git-dir", gitDir, work).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	if err := os.Mkdir(filepath.Join(base, "repo.git"), 0o755); err != nil {
		t.Fatal(err)
	}
	cache, err := validationCheckout(work).CacheDir()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(gitDir, "pose-validations"); cache != want {
		t.Fatalf("validation cache %q, want %q", cache, want)
	}
	batches, err := batchGitDir(work)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(gitDir, "pose-batches"); batches != want {
		t.Fatalf("batch records %q, want %q", batches, want)
	}
}
