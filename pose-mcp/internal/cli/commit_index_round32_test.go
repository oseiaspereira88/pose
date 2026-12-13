package cli

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 32, operator N3: a commit a hook rejects puts back the exact
// index entries it replaced: a partial stage keeps its blob, not the full
// edit staged over it, and a path that had no entry has none again.
func TestARejectedCommitRestoresTheIndexEntries(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	staged := func(p string) string {
		out, _ := exec.Command("git", "-C", root, "show", ":"+p).CombinedOutput()
		return string(out)
	}
	os.WriteFile(filepath.Join(root, "lib/a.go"), []byte("package lib // partial\n"), 0o644)
	git("add", "lib/a.go")
	os.WriteFile(filepath.Join(root, "lib/a.go"), []byte("package lib // partial and more\n"), 0o644)
	os.WriteFile(filepath.Join(root, "lib/new.go"), []byte("package lib\n"), 0o644)
	hook := filepath.Join(root, ".git", "hooks", "pre-commit")
	os.MkdirAll(filepath.Dir(hook), 0o755)
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var code int
	inDir(t, root, func() {
		code, _ = runPose(t, root, "commit", "--spec", "alpha", "-m", "feat: x", "lib/a.go", "lib/new.go")
	})
	if code == 0 {
		t.Fatal("fixture: the hook did not reject the commit")
	}
	if got := staged("lib/a.go"); got != "package lib // partial\n" {
		t.Fatalf("N3: the partial stage was not put back: %q", got)
	}
	if out, _ := exec.Command("git", "-C", root, "ls-files", "--", "lib/new.go").Output(); strings.TrimSpace(string(out)) != "" {
		t.Fatalf("N3: a path with no entry kept one: %q", out)
	}
	// A closed spec's plain commit gives the entries back too.
	if code = commitUnderSpec(root, "gamma", "fix: y", "", nil, []string{"lib/a.go"}, true, render(io.Discard, io.Discard), "pose fixes commit"); code == 0 {
		t.Fatal("fixture: the hook did not reject the closed spec's commit")
	}
	if got := staged("lib/a.go"); got != "package lib // partial\n" {
		t.Fatalf("N3: a closed spec's rejected commit left %q staged", got)
	}
}
