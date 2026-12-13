//go:build unix

package pose

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Batch round 33, Anchor14: a .git moved away after Git named it is not
// recreated empty to hold the lock, and a replacement directory Git does
// not name is refused.
func TestAMovedCommonDirectoryIsNotRecreatedForTheLock(t *testing.T) {
	for _, tc := range []struct {
		name    string
		replace bool
	}{{"moved", false}, {"replaced", true}} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
			afterCommonDirDiscovered = func(common string) {
				os.Rename(common, common+".moved")
				if tc.replace {
					os.Mkdir(common, 0o755)
				}
			}
			t.Cleanup(func() { afterCommonDirDiscovered = nil })
			if r, err := instanceLockRoot(root); err == nil {
				r.Close()
				t.Fatal("Anchor14: the lock was anchored in a directory Git does not name")
			}
			if !tc.replace {
				if _, err := os.Lstat(filepath.Join(root, ".git")); err == nil {
					t.Fatal("Anchor14: the moved .git was recreated")
				}
			}
		})
	}
}
