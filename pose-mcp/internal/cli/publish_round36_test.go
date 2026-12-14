package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Batch round 36, operator Tail9: a step whose kept tail starts just after
// a URL's scheme shows no credentials.
func TestATailCutAfterASchemeShowsNoCredentials(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	pad := strings.Repeat("x", publishTailBytes-len("user:secret@host/repo")-1)
	_, out := publishRunner(t.TempDir(), nil, "sh", "-c", `printf 'https://user:secret@host/repo %s\n' "$0"`, pad)
	if text := publishFailureText("build", 1, out); strings.Contains(text, "secret") {
		t.Fatalf("Tail9: a cut URL kept its credentials: %q", text[:200])
	}
}

// Batch round 36, operator Trailer9: a cleanup that strips lines starting
// with the comment character keeps the trailer of a pose commit.
func TestACommentCharDoesNotDropTheTrailer(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	git("config", "commit.cleanup", "strip")
	git("config", "core.commentChar", "P")
	os.WriteFile(filepath.Join(root, "lib/a.go"), []byte("package lib // edit\n"), 0o644)
	var code int
	var out string
	inDir(t, root, func() {
		code, out = runPose(t, root, "commit", "--spec", "alpha", "-m", "feat: the reader", "lib/a.go")
	})
	if code != 0 {
		t.Fatalf("commit: %d %s", code, out)
	}
	// POSE reads its trailer lines itself, not through Git's trailer
	// parser, which skips comment-character lines.
	msg, _ := exec.Command("git", "-C", root, "log", "-1", "--format=%B").Output()
	if !strings.Contains(string(msg), "\nPOSE-Spec: alpha\n") {
		t.Fatalf("Trailer9: the trailer was dropped: %q", msg)
	}
}
