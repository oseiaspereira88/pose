package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 32, N9, N10, N11 and N17 of pose-operator-scripts-become-verbs.
func TestTheLaneVerbsCheckBeforeTheyChangeAnything(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	git("remote", "add", "origin", remote)
	git("push", "-q", "origin", "main")
	// N11: a URL is neither fetched nor echoed.
	secret := "https://user:s3cret@example.invalid/repo.git"
	var refused publishLines
	if code := fixesStart(root, "x", secret, &refused); code == 0 || strings.Contains(strings.Join(refused.lines, "\n"), "s3cret") {
		t.Fatalf("N11: a URL remote: %d %v", code, refused.lines)
	}
	if code := fixesStart(root, "x", "nosuch", &refused); code == 0 {
		t.Fatal("N11: an unconfigured remote name was fetched")
	}
	// N10: a local branch named like the remote-tracking shorthand does not
	// stand in for the remote's main.
	git("branch", "origin/main", "HEAD")
	if code := fixesStart(root, "fixes", "origin", &publishLines{}); code != 0 {
		t.Fatal("start")
	}
	// N9: the publishing checkout on a lane-named branch commits nothing.
	git("checkout", "-q", "-b", fixesBranchPrefix+"fake")
	var commit laneLines
	if code := fixesCommit(root, root, []string{"--spec", "s", "-m", "x", "lib"}, &commit, &strings.Builder{}); code == 0 || !strings.Contains(strings.Join(commit.lines, "\n"), "publishing checkout") {
		t.Fatalf("N9: the publishing checkout committed as a lane: %d %v", code, commit.lines)
	}
	git("checkout", "-q", "main")
}

type laneLines struct{ publishLines }

func (l *laneLines) Hint(s string) { l.lines = append(l.lines, "HINT "+s) }

// Batch round 40, operator Dirty13: an untracked file makes a checkout
// dirty even when status.showUntrackedFiles hides it.
func TestAHiddenUntrackedFileStillDirtiesTheCheckout(t *testing.T) {
	root, git := suggestChangesRepo(t)
	git("config", "status.showUntrackedFiles", "no")
	if err := os.WriteFile(filepath.Join(root, "stray.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if dirty, err := fixesDirty(root); err != nil || !strings.Contains(dirty, "stray.txt") {
		t.Fatalf("Dirty13: a hidden untracked file read clean: %q %v", dirty, err)
	}
}
