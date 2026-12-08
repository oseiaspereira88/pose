package pose

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A directory lock that cannot be created for a reason other than an
// existing lock says so, instead of naming another writer (batch round 15,
// settings N608).
func TestADirectoryLockFailureIsNotContention(t *testing.T) {
	lock := filepath.Join(t.TempDir(), "missing-parent", "lock")
	_, err := lockInstanceDir(lock, time.Now().Add(time.Second))
	if err == nil || strings.Contains(err.Error(), "another writer") {
		t.Fatalf("a permanent failure read as contention: %v", err)
	}
	held := filepath.Join(t.TempDir(), "lock")
	release, err := lockInstanceDir(held, time.Now().Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := lockInstanceDir(held, time.Now()); err == nil || !strings.Contains(err.Error(), "another writer") {
		t.Fatalf("a held lock is not contention: %v", err)
	}
}
