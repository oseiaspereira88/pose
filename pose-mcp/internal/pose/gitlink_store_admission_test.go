package pose

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// gitlinkStoreFixture is an origin with one child repository of many
// files, and a dispatch worktree with its empty checkout directory.
func gitlinkStoreFixture(t *testing.T) (origin, worktree, runtime, pin string) {
	t.Helper()
	origin = t.TempDir()
	source := filepath.Join(origin, "child")
	files := map[string]string{}
	// Fewer objects than Git's default unpack limit (100): without the
	// fetch's unpackLimit each would be a file of its own.
	for i := range 60 {
		files["f/"+strings.Repeat("a", i%7+1)+string(rune('a'+i%26))+string(rune('a'+i/26))] = strings.Repeat("x", i) + "\n"
	}
	repo := snapshotRepo(t, files)
	if err := os.Rename(repo, source); err != nil {
		t.Fatal(err)
	}
	pin = snapshotTestGit(t, source, "rev-parse", "HEAD")
	runtime = t.TempDir()
	worktree = filepath.Join(runtime, "worktree")
	if err := os.MkdirAll(filepath.Join(worktree, "child"), 0o700); err != nil {
		t.Fatal(err)
	}
	return origin, worktree, runtime, pin
}

// Batch round 27, GL15-StoreEntries: a private store is charged against
// its own entry ceiling before any object is transferred, and the fetch
// keeps one pack, so the charge bounds what the store holds.
func TestAPrivateStoreIsChargedBeforeTransfer(t *testing.T) {
	origin, worktree, runtime, pin := gitlinkStoreFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	refused := reviewGitlinkSetup{
		ctx: ctx, cancel: cancel, hooks: t.TempDir(),
		metadata:           filepath.Join(runtime, reviewGitlinkMetadataDir),
		maxCommittedBytes:  1 << 30,
		maxEntries:         1 << 20,
		metadataMaxEntries: reviewGitlinkStoreEntries - 1,
	}
	if err := refused.checkout(origin, worktree, "child", pin, "child"); err == nil || !strings.Contains(err.Error(), "cleanup entry bound") {
		t.Fatalf("GL15-StoreEntries: a store above its ceiling was admitted: %v", err)
	}
	if _, err := os.Lstat(refused.metadata); !os.IsNotExist(err) {
		t.Fatalf("GL15-StoreEntries: the refused store began transferring: %v", err)
	}
	admitted := refused
	admitted.metadataMaxEntries = reviewGitlinkStoreEntries
	if err := admitted.checkout(origin, worktree, "child", pin, "child"); err != nil {
		t.Fatal(err)
	}
	if admitted.metadataEntries != reviewGitlinkStoreEntries {
		t.Fatalf("GL15-StoreEntries: charged %d", admitted.metadataEntries)
	}
	held := 0
	if err := filepath.WalkDir(admitted.metadata, func(_ string, _ os.DirEntry, err error) error {
		held++
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if held > reviewGitlinkStoreEntries {
		t.Fatalf("GL15-StoreEntries: the store holds %d entries, above its charge of %d", held, reviewGitlinkStoreEntries)
	}
}

// Batch round 27, GL15-TreeBytes: a leafless subtree is listed and counted.
func TestALeaflessSubtreeIsCounted(t *testing.T) {
	listing := []byte("040000 tree 4b825dc642cb6eb9a060e54bf8d69288fbee4904       -\tempty/deeper\x00" +
		"040000 tree 4b825dc642cb6eb9a060e54bf8d69288fbee4904       -\tempty\x00" +
		"100644 blob e69de29bb2d1d6435b5ebf9a5c2b2b0c0c0c0c0c       0\tfile\x00")
	entries, depth := gitTreeInventory(listing)
	if entries != 3 || depth != 1 {
		t.Fatalf("GL15-TreeBytes: entries=%d depth=%d, want 3 and 1", entries, depth)
	}
	if _, _, _, err := reviewGitlinkRecord([]byte("040000 tree 4b825dc642cb6eb9a060e54bf8d69288fbee4904       -\tempty")); err != nil {
		t.Fatalf("GL15-TreeBytes: a tree record was refused: %v", err)
	}
}

// Batch round 27, GL15-Remedy: a private store that cannot be written says
// the objects are present and the runtime directory is what to fix.
func TestAnUnwritableRuntimeSaysWhatToFix(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes through the permissions")
	}
	origin, worktree, runtime, pin := gitlinkStoreFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	setup := reviewGitlinkSetup{
		ctx: ctx, cancel: cancel, hooks: t.TempDir(),
		metadata:          filepath.Join(runtime, reviewGitlinkMetadataDir),
		maxCommittedBytes: 1 << 30, maxEntries: 1 << 20,
	}
	if err := os.Mkdir(setup.metadata, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(setup.metadata, 0o700) })
	info, err := os.Lstat(setup.metadata)
	if err != nil {
		t.Fatal(err)
	}
	setup.metadataOwned = info
	err = setup.checkout(origin, worktree, "child", pin, "child")
	if err == nil || !strings.Contains(err.Error(), "runtime directory") {
		t.Fatalf("GL15-Remedy: %v", err)
	}
}
