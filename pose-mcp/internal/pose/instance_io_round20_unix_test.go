//go:build unix

package pose

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Batch round 20, IO-N1: the cache's ignore rule is written through the
// handle the directory was checked with; a link swapped in afterwards does
// not redirect it.
func TestTheCacheIgnoreRuleLandsInTheCheckedDirectory(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(root, ".pose"), 0o755)
	defer func() { afterInstanceCacheChecked = nil }()
	afterInstanceCacheChecked = func(dir string) {
		os.Rename(dir, dir+".moved")
		os.Symlink(outside, dir)
	}
	EnsureInstanceCache(root)
	if _, err := os.Lstat(filepath.Join(outside, ".gitignore")); err == nil {
		t.Fatal("IO-N1: the ignore rule followed a link swapped in after the check")
	}
	if raw, err := os.ReadFile(filepath.Join(InstancePath(root, "cache")+".moved", ".gitignore")); err != nil || string(raw) != cacheIgnoreRule {
		t.Fatalf("IO-N1: the checked directory did not get the ignore rule: %v", err)
	}
}

// Batch round 20, IO-N3/IO-N4: the governance read view, through which
// settings and transcripts are read in production, opens a disk input
// without waiting on a FIFO swapped in after its preflight.
func TestTheReadViewOpensWithoutWaitingOnAFIFO(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "settings.json")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skip(err)
	}
	done := make(chan struct{})
	go func() {
		if f, err := openGovernanceInput(NativeFiles(), fifo); err == nil {
			f.Close()
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		// Unblock the reader so the test process can end.
		if w, err := os.OpenFile(fifo, os.O_WRONLY, 0); err == nil {
			w.Close()
		}
		t.Fatal("IO-N3/IO-N4: the read view waited on a FIFO")
	}
}

// Batch round 23, IO4Projection: the settings read through a governance
// read view over the disk is bound to the confined read, which never
// follows a link in the instance path; a policy directory that is a link
// inside the project is refused there too.
func TestSettingsThroughTheReadViewUseTheConfinedRead(t *testing.T) {
	root := t.TempDir()
	elsewhere := filepath.Join(root, "elsewhere")
	if err := os.MkdirAll(elsewhere, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(elsewhere, filepath.Base(SettingsPath(root))), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	policy := InstancePath(root, "policy")
	if err := os.MkdirAll(filepath.Dir(policy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, policy); err != nil {
		t.Fatal(err)
	}
	s := ProjectRead{Root: root}
	var readErr error
	var exists bool
	_ = WithReviewOperationView(s, func(op ProjectRead) {
		_, exists, readErr = readSettingsRaw(FilesOrNative(op.FS), root)
	})
	if readErr == nil && exists {
		t.Fatal("IO4Projection: settings behind a linked policy directory were read through the view")
	}
	// Control: a plain policy directory is read.
	if err := os.Remove(policy); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(elsewhere, policy); err != nil {
		t.Fatal(err)
	}
	_ = WithReviewOperationView(s, func(op ProjectRead) {
		_, exists, readErr = readSettingsRaw(FilesOrNative(op.FS), root)
	})
	if readErr != nil || !exists {
		t.Fatalf("control: plain settings were not read: %v %v", exists, readErr)
	}
}

// Batch round 23, IO4Cache: the handle OpenInstanceCache returns is the
// directory its checks were made with; a cache directory swapped after the
// checks does not receive what the caller then publishes.
func TestTheInstanceCacheHandleIsTheCheckedDirectory(t *testing.T) {
	root := t.TempDir()
	if _, err := EnsureInstanceCache(root); err != nil {
		t.Fatal(err)
	}
	cacheDir := InstancePath(root, "cache")
	moved := filepath.Join(root, "checked-cache")
	afterInstanceCacheChecked = func(dir string) {
		if err := os.Rename(dir, moved); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	defer func() { afterInstanceCacheChecked = nil }()
	_, handle, err := OpenInstanceCache(root)
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()
	if err := PublishIn(handle, "record.json", []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, "record.json")); err == nil {
		t.Fatal("IO4Cache: the record landed in the directory swapped in after the checks")
	}
	if _, err := os.Stat(filepath.Join(moved, "record.json")); err != nil {
		t.Fatalf("IO4Cache: the record is not in the checked directory: %v", err)
	}
}

// Batch round 24, N1: through a governance read view, the settings capture
// is the confined read itself: the view holds the bytes read through the
// confined descriptor, with that descriptor's identity as its witness.
func TestTheSettingsCaptureIsTheConfinedRead(t *testing.T) {
	root := t.TempDir()
	path := SettingsPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	var obs *governanceReadFileObservation
	var readErr error
	_ = WithReviewOperationView(ProjectRead{Root: root}, func(op ProjectRead) {
		_, _, readErr = readSettingsRaw(FilesOrNative(op.FS), root)
		view, _ := governanceReadViewFromFiles(FilesOrNative(op.FS))
		if view == nil {
			t.Fatal("no read view")
		}
		v := view.route(path, "", "")
		v.mu.Lock()
		obs = v.files[v.pathKey(path)]
		v.mu.Unlock()
	})
	if readErr != nil {
		t.Fatal(readErr)
	}
	if obs == nil || !obs.confined || string(obs.bytes) != "{}" {
		t.Fatalf("N1: the view's capture is not the confined read: %+v", obs)
	}
	disk, _ := os.Stat(path)
	if !os.SameFile(disk, obs.witness) {
		t.Fatal("N1: the capture's witness is not the read file")
	}
}
