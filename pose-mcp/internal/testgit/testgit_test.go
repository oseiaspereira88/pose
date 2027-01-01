package testgit

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestMain drops an inherited repository before any test of this package
// runs Git: the package's own fixtures run git before (and without) Isolate,
// so under `git bisect run` or a hook they would act on the caller's
// repository (batch round 24 of test-git-ignores-an-inherited-repository,
// F1).
func TestMain(m *testing.M) {
	for _, name := range repositoryVariables {
		os.Unsetenv(name)
	}
	os.Exit(m.Run())
}

// commitSpawnsMaintenance commits once in a fresh repository and reports
// whether git started its detached automatic maintenance, read from git's own
// trace2 event stream rather than inferred from timing.
func commitSpawnsMaintenance(t *testing.T) bool {
	t.Helper()
	dir := t.TempDir()
	trace := filepath.Join(t.TempDir(), "trace.json")
	run := func(env []string, args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		cmd.Env = append(os.Environ(), env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	run(nil, "init", "-q")
	run([]string{"GIT_TRACE2_EVENT=" + trace}, "commit", "-q", "--allow-empty", "-m", "probe")
	raw, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains(string(raw), `"git","maintenance"`)
}

func TestIsolatedCommitStartsNoBackgroundMaintenance(t *testing.T) {
	t.Run("default configuration starts it", func(t *testing.T) {
		// The defect the isolation exists for: an empty global config, as on a
		// CI runner, leaves automatic maintenance on.
		t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
		if !commitSpawnsMaintenance(t) {
			t.Skip("this git does not run automatic maintenance after a commit")
		}
	})
	t.Run("isolated configuration does not", func(t *testing.T) {
		t.Setenv("GIT_CONFIG_GLOBAL", os.Getenv("GIT_CONFIG_GLOBAL"))
		cleanup, err := Isolate()
		if err != nil {
			t.Fatal(err)
		}
		defer cleanup()
		if commitSpawnsMaintenance(t) {
			t.Fatal("a commit under Isolate still started git maintenance")
		}
	})
}

// A suite run under `git bisect run` or a hook inherits GIT_DIR; a fixture's
// git command must still act on its own temporary repository.
func TestIsolateDropsAnInheritedRepository(t *testing.T) {
	outer := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", outer).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	t.Setenv("GIT_DIR", filepath.Join(outer, ".git"))
	cleanup, err := Isolate()
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	bare := t.TempDir()
	if out, err := exec.Command("git", "-C", bare, "init", "-q", "--bare").CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %v %s", err, out)
	}
	out, err := exec.Command("git", "-C", outer, "config", "--get", "core.bare").Output()
	if err != nil || strings.TrimSpace(string(out)) != "false" {
		t.Fatalf("the inherited repository was reinitialized: core.bare=%q err=%v", out, err)
	}
	if _, err := os.Stat(filepath.Join(bare, "HEAD")); err != nil {
		t.Fatalf("the fixture repository was not created: %v", err)
	}
}

// Batch round 26, RepoMetadataIsolation: every variable git itself calls
// repository-local is dropped.
func TestIsolationCoversEveryRepositoryLocalVariable(t *testing.T) {
	out, err := exec.Command("git", "rev-parse", "--local-env-vars").Output()
	if err != nil {
		t.Skipf("git rev-parse --local-env-vars: %v", err)
	}
	for _, name := range strings.Fields(string(out)) {
		if !slices.Contains(repositoryVariables, name) {
			t.Errorf("RepoMetadataIsolation: %s is repository-local and not dropped", name)
		}
	}
}

// Batch round 28, N5-ConfigCleanup: the cleanup gives back the global
// configuration it replaced instead of leaving it on the removed file.
func TestIsolateCleanupRestoresTheGlobalConfig(t *testing.T) {
	prior := filepath.Join(t.TempDir(), "prior-gitconfig")
	t.Setenv("GIT_CONFIG_GLOBAL", prior)
	cleanup, err := Isolate()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("GIT_CONFIG_GLOBAL") == prior {
		t.Fatal("Isolate did not set its own configuration")
	}
	cleanup()
	if got := os.Getenv("GIT_CONFIG_GLOBAL"); got != prior {
		t.Fatalf("N5-ConfigCleanup: GIT_CONFIG_GLOBAL is %q after the cleanup, want %q", got, prior)
	}
}

// TestIsolateGivesTheSuiteAPrivateTempDir: what a suite (and the pose
// processes it starts) leaves under TMPDIR outside t.TempDir, read-only
// directories included, goes with the cleanup, and the caller's TMPDIR comes
// back (spec pose-reclaims-its-own-leftovers R6).
func TestIsolateGivesTheSuiteAPrivateTempDir(t *testing.T) {
	outer := t.TempDir()
	// Windows reads TMP or TEMP, not TMPDIR (batch round 37, reclaims
	// S13).
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, outer)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.Getenv("GIT_CONFIG_GLOBAL"))
	cleanup, err := Isolate()
	if err != nil {
		t.Fatal(err)
	}
	private := os.TempDir()
	if private == outer || !strings.HasPrefix(private, outer+string(filepath.Separator)) {
		cleanup()
		t.Fatalf("TMPDIR under Isolate is %q, want a directory of its own under %q", private, outer)
	}
	left, err := os.MkdirTemp("", "pose-review-run-")
	if err != nil {
		cleanup()
		t.Fatal(err)
	}
	locked := filepath.Join(left, "worktree")
	if err := os.MkdirAll(filepath.Join(locked, "objects"), 0o700); err != nil {
		cleanup()
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o500); err != nil {
		cleanup()
		t.Fatal(err)
	}
	cleanup()
	if got := os.Getenv("TMPDIR"); got != outer {
		t.Fatalf("TMPDIR is %q after the cleanup, want %q", got, outer)
	}
	entries, err := os.ReadDir(outer)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("R6: the cleanup left %v in the caller's TMPDIR", names)
	}
}

// Batch round 33, N8: TMP and TEMP, which os.TempDir reads on Windows, point
// at the isolated directory too and come back with the cleanup.
func TestIsolateSetsEveryTempVariable(t *testing.T) {
	outer := t.TempDir()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, outer)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.Getenv("GIT_CONFIG_GLOBAL"))
	cleanup, err := Isolate()
	if err != nil {
		t.Fatal(err)
	}
	private := os.Getenv("TMPDIR")
	for _, name := range []string{"TMP", "TEMP"} {
		if got := os.Getenv(name); got != private {
			cleanup()
			t.Fatalf("N8: %s is %q under Isolate, want the isolated %q", name, got, private)
		}
	}
	cleanup()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		if got := os.Getenv(name); got != outer {
			t.Fatalf("%s is %q after the cleanup, want %q", name, got, outer)
		}
	}
}

// A machine whose host name gives git no identity still commits, and the
// configuration pairs of an inherited GIT_CONFIG_COUNT go with the count.
func TestIsolateDoesNotDependOnTheMachinesGitSetup(t *testing.T) {
	for name, value := range map[string]string{"GIT_CONFIG_COUNT": "1", "GIT_CONFIG_KEY_0": "user.useConfigOnly", "GIT_CONFIG_VALUE_0": "true"} {
		t.Setenv(name, value)
	}
	cleanup, err := Isolate()
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GIT_CONFIG_KEY_") || strings.HasPrefix(kv, "GIT_CONFIG_VALUE_") {
			t.Errorf("%s outlived its count", kv)
		}
	}
	root := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.useConfigOnly=true", "commit", "-q", "--allow-empty", "-m", "first"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
}
