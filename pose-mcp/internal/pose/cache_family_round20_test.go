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
