package cli

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 38, operator Remote11: an empty remote name is no remote.
func TestAnEmptyRemoteIsNoRemote(t *testing.T) {
	t.Parallel()
	root := newGitRepo(t)
	if err := requireConfiguredRemote(root, ""); err == nil {
		t.Fatal("Remote11: an empty remote name was accepted")
	}
}

// Batch round 39, operator Push12: push.recurseSubmodules=only never stands
// in for the planned branch.
func TestThePlannedBranchIsPushedWhateverTheSubmoduleSetting(t *testing.T) {
	root, git := suggestChangesRepo(t)
	withCommitIdentity(t, root)
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	git("remote", "add", "origin", remote)
	git("config", "push.recurseSubmodules", "only")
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
		t.Fatalf("Push12: the remote holds %q", refs)
	}
}
