package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Batch review round 10, layout-declaration-follows-instance-symlink: an
// instance directory that is a link is refused before anything is written.
func TestInstallRefusesALinkedInstanceDirectory(t *testing.T) {
	t.Parallel()
	root := newGitRepo(t)
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(root, ".pose")); err != nil {
		t.Skip(err)
	}
	var out, errOut bytes.Buffer
	if code := Main([]string{"install", root, "--skip-mcp"}, &out, &errOut); code == 0 {
		t.Fatal("an install through a linked .pose succeeded")
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Fatalf("the install wrote through the link: %v", entries)
	}
}
