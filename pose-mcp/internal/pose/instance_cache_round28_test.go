package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Batch round 28, Cache13TrackingBound: the tracking probe answers yes or
// no without the whole listing, and reports a Git that fails.
func TestTheTrackingProbeAnswersYesOrNo(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	if tracked, err := gitTracksAny(root, ".pose/cache"); err != nil || tracked {
		t.Fatalf("an empty index: %v %v", tracked, err)
	}
	dir := filepath.Join(root, ".pose", "cache")
	os.MkdirAll(dir, 0o755)
	for i := 0; i < 50; i++ {
		os.WriteFile(filepath.Join(dir, "f"+string(rune('a'+i%26))+string(rune('a'+i/26))), []byte("x"), 0o644)
	}
	git("add", "-A")
	if tracked, err := gitTracksAny(root, ".pose/cache"); err != nil || !tracked {
		t.Fatalf("Cache13TrackingBound: a tracked cache: %v %v", tracked, err)
	}
	if _, err := gitTracksAny(filepath.Join(root, "missing"), "x"); err == nil {
		t.Fatal("a Git that fails was taken for nothing tracked")
	}
}

// Batch round 28, Cache13LockInventory: the engine's lock directory stays.
func TestTheLockDirectoryIsNoUnknownEntry(t *testing.T) {
	if !layoutRootFixed[".locks"] {
		t.Fatal("Cache13LockInventory: .pose/.locks is unknown to the migration inventory")
	}
}

