package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 33, operator N9: what a rejecting hook prints is shown with
// URL credentials redacted and terminal controls removed.
func TestARejectingHookIsShownSanitized(t *testing.T) {
	root, _ := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	os.WriteFile(filepath.Join(root, "lib/a.go"), []byte("package lib // edit\n"), 0o644)
	hook := filepath.Join(root, ".git", "hooks", "pre-commit")
	os.MkdirAll(filepath.Dir(hook), 0o755)
	script := "#!/bin/sh\nprintf 'push to https://user:s3cret@example.com/r.git \\033]0;title\\007 failed\\n'\nexit 1\n"
	if err := os.WriteFile(hook, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	var code int
	var out string
	inDir(t, root, func() {
		code, out = runPose(t, root, "commit", "--spec", "alpha", "-m", "feat: x", "lib/a.go")
	})
	if code == 0 {
		t.Fatal("fixture: the hook did not reject the commit")
	}
	if strings.Contains(out, "s3cret") || strings.Contains(out, "\x1b") || strings.Contains(out, "\x07") {
		t.Fatalf("N9: the hook output was shown raw: %q", out)
	}
	if !strings.Contains(out, "https://***@example.com") {
		t.Fatalf("N9: the redacted hook output is missing: %q", out)
	}
}
