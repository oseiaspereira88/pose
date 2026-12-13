//go:build unix

package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 33, N11: a link at the lane path that names the publishing
// checkout, switched to the lane's branch, is not taken for the lane, and
// nothing is merged into the checkout.
func TestALaneLinkToThePublishingCheckoutIsRefused(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	git("remote", "add", "origin", remote)
	git("push", "-q", "origin", "main")
	git("checkout", "-q", "-b", fixesBranchPrefix+"x")
	if err := os.Symlink(root, fixesLanePath(root, "x")); err != nil {
		t.Fatal(err)
	}
	head := func() string {
		out, _ := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
		return string(out)
	}
	before := head()
	var lines publishLines
	if code := fixesStart(root, "x", "origin", &lines); code == 0 || !strings.Contains(strings.Join(lines.lines, "\n"), "is a link") {
		t.Fatalf("N11: a link to the publishing checkout was taken for the lane: %d %v", code, lines.lines)
	}
	if after := head(); after != before {
		t.Fatalf("N11: the publishing checkout moved: %s -> %s", before, after)
	}
}
