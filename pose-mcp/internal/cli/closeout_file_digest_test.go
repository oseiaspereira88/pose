package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 15, close-orders N11: a dirty link is described, never
// followed, and an unreadable file is not taken for an absent one.
func TestTheDirtyDigestDoesNotFollowOrHide(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	target := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(target, []byte("secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if got := closeoutFileDigest(root, "link"); !strings.HasPrefix(got, "kind:") {
		t.Fatalf("a link was followed: %s", got)
	}
	if err := os.WriteFile(filepath.Join(root, "locked"), []byte("x"), 0o000); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() != 0 {
		if got := closeoutFileDigest(root, "locked"); got == "absent" {
			t.Fatal("an unreadable file was taken for an absent one")
		}
	}
}
