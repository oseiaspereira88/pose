package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 33, operator N13: a path added with intent to add is refused
// before anything is staged: a rejected commit could not put it back with
// its flag, and would leave a staged empty file.
func TestAnIntentToAddPathIsRefusedBeforeStaging(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	os.WriteFile(filepath.Join(root, "lib/new.go"), []byte("package lib\n"), 0o644)
	git("add", "-N", "lib/new.go")
	var code int
	var out string
	inDir(t, root, func() {
		code, out = runPose(t, root, "commit", "--spec", "alpha", "-m", "feat: x", "lib/new.go")
	})
	if code == 0 || !strings.Contains(out, "intent to add") {
		t.Fatalf("N13: an intent-to-add path was committed or not named: %d %s", code, out)
	}
	visible, _ := exec.Command("git", "-C", root, "diff", "--cached", "--name-only", "--ita-invisible-in-index", "--", "lib/new.go").Output()
	if strings.TrimSpace(string(visible)) != "" {
		t.Fatalf("N13: the intent-to-add entry became a staged file: %q", visible)
	}
}
