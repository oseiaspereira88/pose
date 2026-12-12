package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 20, CacheTracked: a cache whose entries Git tracks is refused
// with the way to untrack them.
func TestACacheGitTracksIsRefused(t *testing.T) {
	root := relocationRepo(t)
	if _, err := EnsureInstanceCache(root); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(InstancePath(root, "cache"), "memo.json")
	os.WriteFile(entry, []byte("{}"), 0o644)
	if out, err := exec.Command("git", "-C", root, "add", "-f", "--", entry).CombinedOutput(); err != nil {
		t.Fatalf("git add: %v %s", err, out)
	}
	if _, err := EnsureInstanceCache(root); err == nil || !strings.Contains(err.Error(), "git rm -r --cached") {
		t.Fatalf("CacheTracked: a tracked cache was used: %v", err)
	}
}

// Batch round 20, CacheFallbackLock: outside Git the instance locks are not
// in the cache, which may be deleted at any time.
func TestNonGitLocksAreNotInTheCache(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose"), 0o755)
	dir, err := instanceLockDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(dir+string(filepath.Separator), InstancePath(root, "cache")+string(filepath.Separator)) {
		t.Fatalf("CacheFallbackLock: the lock directory %s is in the disposable cache", dir)
	}
}

// Batch round 21, Cache6TrackingError: a Git project whose index cannot be
// listed is refused, not taken as untracked.
func TestAnUnreadableIndexDoesNotPassTheCache(t *testing.T) {
	root := relocationRepo(t)
	if _, err := EnsureInstanceCache(root); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(root, ".git", "index"), []byte("not an index"), 0o644)
	if _, err := EnsureInstanceCache(root); err == nil || !strings.Contains(err.Error(), "cannot be established") {
		t.Fatalf("Cache6TrackingError: an unreadable index passed: %v", err)
	}
}

// Batch round 28, Cache13LockSplit: a project in a Git work tree whose Git
// lookup fails is refused, never sent to .pose/.locks beside writers that
// hold the common-directory lock; an empty .git directory is no repository.
func TestAFailedGitLookupInAGitTreeTakesNoFallbackLock(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose"), 0o755)
	// A .git directory with HEAD that Git cannot read.
	os.MkdirAll(filepath.Join(root, ".git"), 0o755)
	os.WriteFile(filepath.Join(root, ".git", "HEAD"), []byte("garbage\n"), 0o644)
	if dir, err := instanceLockDir(root); err == nil {
		t.Fatalf("Cache13LockSplit: a broken Git tree took the fallback lock %s", dir)
	}
	// A worktree's .git file pointing nowhere.
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, ".pose"), 0o755)
	os.WriteFile(filepath.Join(other, ".git"), []byte("gitdir: /nonexistent/x\n"), 0o644)
	if dir, err := instanceLockDir(other); err == nil {
		t.Fatalf("Cache13LockSplit: a broken worktree link took the fallback lock %s", dir)
	}
	// Batch round 29, Cache14LockAlias: a .git link to a repository whose
	// lookup fails is a repository too.
	real := t.TempDir()
	os.WriteFile(filepath.Join(real, "HEAD"), []byte("garbage\n"), 0o644)
	linked := t.TempDir()
	os.MkdirAll(filepath.Join(linked, ".pose"), 0o755)
	if err := os.Symlink(real, filepath.Join(linked, ".git")); err != nil {
		t.Fatal(err)
	}
	if dir, err := instanceLockDir(linked); err == nil {
		t.Fatalf("Cache14LockAlias: a linked Git directory took the fallback lock %s", dir)
	}
	// An empty .git directory is not a repository: the fallback applies.
	empty := t.TempDir()
	os.MkdirAll(filepath.Join(empty, ".pose"), 0o755)
	os.MkdirAll(filepath.Join(empty, ".git"), 0o755)
	if _, err := instanceLockDir(empty); err != nil {
		t.Fatalf("an empty .git directory refused the fallback lock: %v", err)
	}
}
