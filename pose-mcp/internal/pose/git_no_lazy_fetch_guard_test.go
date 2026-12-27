package pose

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch review round 7 (N1, N2): with a Git that would fetch missing
// objects, a partial repository nested inside a standalone gitlink is found,
// and a configuration that cannot be read refuses instead of passing.
func TestNoLazyFetchGuardFollowsNestedGitlinksAndFailsClosed(t *testing.T) {
	saved := gitHonorsNoLazyFetch
	gitHonorsNoLazyFetch = func() bool { return false }
	defer func() { gitHonorsNoLazyFetch = saved }()
	git := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=a@b", "-c", "user.name=a", "-c", "protocol.file.allow=always"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	base := t.TempDir()
	repo := func(name string) string {
		dir := filepath.Join(base, name)
		os.MkdirAll(dir, 0o755)
		git(dir, "init", "-q")
		os.WriteFile(filepath.Join(dir, "f"), []byte(name), 0o644)
		git(dir, "add", "f")
		git(dir, "commit", "-q", "-m", name)
		return dir
	}
	inner, middle, outer := repo("inner"), repo("middle"), repo("outer")
	// middle holds inner as a standalone checkout, and outer holds middle.
	git(middle, "clone", "-q", inner, "inner")
	git(middle, "update-index", "--add", "--cacheinfo", "160000,"+strings.TrimSpace(revParse(t, inner))+",inner")
	git(middle, "commit", "-q", "-m", "gitlink")
	git(outer, "clone", "-q", middle, "middle")
	git(filepath.Join(outer, "middle"), "clone", "-q", inner, "inner")
	git(outer, "update-index", "--add", "--cacheinfo", "160000,"+strings.TrimSpace(revParse(t, middle))+",middle")
	git(outer, "commit", "-q", "-m", "gitlink")
	if err := RequireNoLazyFetchContext(context.Background(), outer); err != nil {
		t.Fatalf("full clones were refused: %v", err)
	}
	git(filepath.Join(outer, "middle", "inner"), "config", "remote.origin.partialclonefilter", "blob:none")
	if err := RequireIndexNoLazyFetch(outer, []ArtifactClaim{{Path: "f"}}); err != nil {
		t.Fatalf("unselected nested repository blocked index: %v", err)
	}
	if err := RequireIndexNoLazyFetch(outer, []ArtifactClaim{{NewPath: "middle"}}); err == nil || !strings.Contains(err.Error(), "partial clone") {
		t.Fatalf("selected nested repository was skipped: %v", err)
	}
	if err := RequireNoLazyFetchContext(context.Background(), outer); err == nil || !strings.Contains(err.Error(), "partial clone") {
		t.Fatalf("a partial repository two gitlinks deep was not found: %v", err)
	}
	git(filepath.Join(outer, "middle", "inner"), "config", "--unset", "remote.origin.partialclonefilter")
	git(filepath.Join(outer, "middle", "inner"), "config", "remote.origin.promisor", "not-a-bool")
	if err := RequireNoLazyFetchContext(context.Background(), outer); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Fatalf("an unreadable configuration passed: %v", err)
	}
}

func revParse(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// Batch review round 8, N1: the partial-clone state is read from the
// repository's configuration, not from one the environment injects.
func TestPartialCloneStateIgnoresEnvironmentConfig(t *testing.T) {
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "remote.origin.partialclonefilter")
	t.Setenv("GIT_CONFIG_VALUE_0", "blob:none")
	partial, err := repositoryPartialCloneState(context.Background(), dir)
	if err != nil || partial {
		t.Fatalf("an injected configuration was read: partial=%v err=%v", partial, err)
	}
}

// Batch review round 9, git-config-view-mismatch: with a Git that would
// fetch, configuration injected through the environment is refused, since the
// object readers would see it and the repository's files do not.
func TestNoLazyFetchGuardRefusesInjectedConfiguration(t *testing.T) {
	saved := gitHonorsNoLazyFetch
	gitHonorsNoLazyFetch = func() bool { return false }
	defer func() { gitHonorsNoLazyFetch = saved }()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "remote.origin.promisor")
	t.Setenv("GIT_CONFIG_VALUE_0", "true")
	if err := RequireNoLazyFetchContext(context.Background(), dir); err == nil || !strings.Contains(err.Error(), "GIT_CONFIG_COUNT") {
		t.Fatalf("injected configuration was not refused: %v", err)
	}
}
