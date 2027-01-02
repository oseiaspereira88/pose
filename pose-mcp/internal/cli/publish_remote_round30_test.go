package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 30, N10, N6 and N25: a remote is named only as one the
// repository configures, so a credentialed URL never reaches the plan; Git
// diagnostics are shown with URL credentials redacted, terminal controls
// removed and their length bounded.
func TestPublishNamesOnlyConfiguredRemotesAndSanitizesGit(t *testing.T) {
	t.Parallel()
	root := newGitRepo(t)
	writeCloseoutCLIFile(t, root, "README.md", "x\n")
	groupGit(t, root, "add", "README.md")
	groupGit(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "base")
	if code, out := runPose(t, root, "publish", "--remote", "origin", "--dry-run"); code == 0 {
		t.Fatalf("fixture: an unconfigured remote name was accepted: %s", out)
	}
	groupGit(t, root, "remote", "add", "origin", "https://example.invalid/x.git")
	if code, out := runPose(t, root, "publish", "--remote", "origin", "--dry-run"); code != 0 || !strings.Contains(out, "publish.plan=") {
		t.Fatalf("fixture: a configured remote has no plan: %d %s", code, out)
	}
	code, out := runPose(t, root, "publish", "--remote", "https://user:s3cret@example.invalid/x.git", "--dry-run")
	if code == 0 || strings.Contains(out, "s3cret") {
		t.Fatalf("N10: a URL remote reached the plan: %d %s", code, out)
	}
	got := sanitizeGitDiagnostic("fatal: https://user:s3cret@example.invalid/x.git\x1b[2J\n" + strings.Repeat("x", 10000))
	if strings.Contains(got, "s3cret") || strings.ContainsRune(got, '\x1b') || len(got) > gitDiagnosticMaxBytes+64 || !strings.Contains(got, "more bytes not shown") {
		t.Fatalf("N6/N25: the diagnostic is not sanitized: %q", got[:min(200, len(got))])
	}
}

// Batch round 30, N2: the index commit is pinned; an amended child carrying
// another file, made while check runs, is not pushed.
func TestPublishPushesOnlyThePinnedIndexCommit(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	git("remote", "add", "origin", remote)
	saved := publishRunner
	t.Cleanup(func() { publishRunner = saved })
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		if name == "git" {
			return saved(dir, env, name, args...)
		}
		switch args[0] {
		case "index":
			os.MkdirAll(filepath.Join(root, ".pose/indexes"), 0o755)
			os.WriteFile(filepath.Join(root, ".pose/indexes/spec-graph.json"), []byte("{\"n\":2}\n"), 0o644)
		case "check":
			os.WriteFile(filepath.Join(root, "unchecked.txt"), []byte("x\n"), 0o644)
			git("add", "unchecked.txt")
			git("commit", "-q", "--amend", "--no-edit")
		}
		return 0, "ok"
	}
	var lines publishLines
	code := publishSteps(root, "alpha", "origin", &lines)
	if pushed, err := exec.Command("git", "-C", remote, "rev-parse", "--verify", "-q", "main").Output(); code == 0 || (err == nil && len(pushed) > 0) {
		t.Fatalf("N2: an amended index commit was pushed: %d %v", code, lines.lines)
	}
	if !strings.Contains(strings.Join(lines.lines, "\n"), "HEAD moved") {
		t.Fatalf("N2: the refusal does not say HEAD moved: %v", lines.lines)
	}
}

// Batch round 30, N9 and N24: a tag named like the branch does not change
// the ref pushed, and push.followTags sends no tag the plan did not name.
func TestPublishPushesTheBranchRefAndNoTags(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	git("remote", "add", "origin", remote)
	git("tag", "-a", "-m", "same name", "main")
	git("config", "push.followTags", "true")
	saved := publishRunner
	t.Cleanup(func() { publishRunner = saved })
	publishRunner = func(dir string, env []string, name string, args ...string) (int, string) {
		if name == "git" {
			return saved(dir, env, name, args...)
		}
		return 0, "ok"
	}
	var lines publishLines
	if code := publishSteps(root, "", "origin", &lines); code != 0 {
		t.Fatalf("publish: %v", lines.lines)
	}
	refs, _ := exec.Command("git", "-C", remote, "for-each-ref", "--format=%(refname)").Output()
	if strings.TrimSpace(string(refs)) != "refs/heads/main" {
		t.Fatalf("N9/N24: the remote holds %q", refs)
	}
}
