package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 20, ScaffoldStagingCleanup: another staging-shaped file in the
// instance directory is kept; since batch round 23 (Round6Staging) the
// declaration's own residue is kept and named too.
func TestTheInstallKeepsStagingFilesItDidNotWrite(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	other := filepath.Join(repo, ".pose", ".notes.md.42.tmp")
	if err := os.MkdirAll(filepath.Dir(other), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errB bytes.Buffer
	cmdInstall([]string{repo, "--skip-mcp"}, &out, &errB)
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("ScaffoldStagingCleanup: the install removed a file it did not write: %v\n%s%s", err, out.String(), errB.String())
	}
}

// Batch round 20, ScaffoldNonGitLock: two spellings of one directory outside
// Git serialize on one install lock.
func TestTheNonGitInstallLockFollowsThePhysicalDirectory(t *testing.T) {
	// The refusal is proved without waiting the production bound (spec
	// pose-validation-and-review-cost-less R5).
	saved := posemodel.LockFileWait
	posemodel.LockFileWait = 300 * time.Millisecond
	t.Cleanup(func() { posemodel.LockFileWait = saved })
	dir := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip(err)
	}
	release, err := posemodel.LockInstall(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	done := make(chan error, 1)
	go func() {
		second, err := posemodel.LockInstall(link)
		if err == nil {
			second()
		}
		done <- err
	}()
	if err := <-done; err == nil {
		t.Fatal("ScaffoldNonGitLock: a second spelling of the directory took the install lock")
	}
}

// Batch round 20, ScaffoldWrappedInstallLock: pose update's read view over
// the native files is native for the install's lock and cleanup.
func TestTheUpdateReadViewWritesNativeFiles(t *testing.T) {
	t.Parallel()
	view := &updateReadView{Files: posemodel.NativeFiles(), seen: map[string]bool{}}
	if !posemodel.IsNativeFiles(view) {
		t.Fatal("ScaffoldWrappedInstallLock: the update's read view skips the install lock")
	}
}

// Batch round 21, Scaffold4StagingOwnership: only the declaration's exact
// staging name is classified as the declaration's residue, which the install
// names and keeps (batch round 23, Round6Staging; round 27,
// Scaffold10TestName).
func TestOnlyTheDeclarationsExactStagingNameIsClassified(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		".project.json.42.tmp":       true,
		".project.json.notes.42.tmp": false,
		".project.json.4a2.tmp":      false,
		".project.json..tmp":         false,
		".project.json.42":           false,
	} {
		if got := isProjectDeclarationStaging(name); got != want {
			t.Errorf("Scaffold4StagingOwnership: %s → %v, want %v", name, got, want)
		}
	}
}
