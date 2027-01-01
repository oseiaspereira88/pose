// Package testgit isolates the git processes a test binary starts (spec
// test-git-repos-run-no-background-maintenance).
//
// After a commit, git starts `maintenance run --auto` detached. It keeps
// repacking objects under .git/ after the command that triggered it has
// returned, so a test's TempDir cleanup can race it and fail with
// "unlinkat .../.git/objects: directory not empty" — observed on CI and locally
// under the full suite's load, in tests that commit many times. Pointing
// GIT_CONFIG_GLOBAL at a file that disables automatic maintenance removes the
// background writer. It also keeps the developer's ~/.gitconfig (hooks paths,
// signing, aliases) out of tests, which CI runners already lack. The file
// names a committer, because git refuses to commit on a machine whose host name
// gives it none.
package testgit

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const config = `[maintenance]
	auto = false
[gc]
	auto = 0
	autoDetach = false
[user]
	name = POSE Tests
	email = pose@example.invalid
`

// repositoryVariables point git at a repository other than the one its
// working directory finds. A suite started under `git bisect run` or a hook
// inherits GIT_DIR: a fixture's `git -C <temp> init --bare` then reinitialized
// the developer's clone as bare, and its `git config user.name` wrote the
// fixture identity into the clone (2026-12-10).
var repositoryVariables = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR",
	"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE",
	"GIT_PREFIX", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
	// Every repository-local variable git names (`git rev-parse
	// --local-env-vars`): shallow and graft files and replace refs also
	// designate metadata outside the fixture (batch round 26,
	// RepoMetadataIsolation).
	"GIT_IMPLICIT_WORK_TREE", "GIT_GRAFT_FILE", "GIT_SHALLOW_FILE",
	"GIT_NO_REPLACE_OBJECTS", "GIT_REPLACE_REF_BASE",
}

// Isolate points GIT_CONFIG_GLOBAL at a config without automatic maintenance,
// drops the variables that point git at another repository, points TMPDIR at
// a directory of its own, and returns a function that removes that directory
// and gives back both variables. Call it from TestMain before m.Run.
//
// The private TMPDIR is what keeps a suite from leaving its runs behind: the
// review runtimes, batch worktrees and fixture repositories the tests (and
// the pose processes they start, which inherit TMPDIR) create outside
// t.TempDir end up under it and go with it. A machine running the suites
// accumulated about 21 thousand such entries, 100 GiB, in its TMPDIR (spec
// pose-reclaims-its-own-leftovers R6).
func Isolate() (func(), error) {
	for _, name := range repositoryVariables {
		if err := os.Unsetenv(name); err != nil {
			return func() {}, err
		}
	}
	// The pairs GIT_CONFIG_COUNT counts go with it. Without the count git reads
	// none, but the engine sees a Git variable it does not know and turns its
	// patch reuse off.
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "GIT_CONFIG_KEY_") || strings.HasPrefix(name, "GIT_CONFIG_VALUE_") {
			if err := os.Unsetenv(name); err != nil {
				return func() {}, err
			}
		}
	}
	dir, err := os.MkdirTemp("", "pose-testgit-")
	if err != nil {
		return func() {}, err
	}
	path := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(path, []byte(config), 0o644); err != nil {
		_ = os.RemoveAll(dir)
		return func() {}, err
	}
	previous, had := os.LookupEnv("GIT_CONFIG_GLOBAL")
	if err := os.Setenv("GIT_CONFIG_GLOBAL", path); err != nil {
		_ = os.RemoveAll(dir)
		return func() {}, err
	}
	tmp := filepath.Join(dir, "tmp")
	if err := os.Mkdir(tmp, 0o700); err != nil {
		restoreEnv("GIT_CONFIG_GLOBAL", previous, had)
		_ = os.RemoveAll(dir)
		return func() {}, err
	}
	// os.TempDir reads TMPDIR on Unix and TMP or TEMP on Windows: all three
	// point at the isolated directory, so no platform's suite writes to the
	// real one (batch round 33, N8).
	type saved struct {
		value string
		had   bool
	}
	prior := map[string]saved{}
	restoreTemp := func() {
		for name, p := range prior {
			if os.Getenv(name) == tmp {
				restoreEnv(name, p.value, p.had)
			}
		}
	}
	for _, name := range tempVariables {
		value, set := os.LookupEnv(name)
		prior[name] = saved{value, set}
		if err := os.Setenv(name, tmp); err != nil {
			restoreTemp()
			restoreEnv("GIT_CONFIG_GLOBAL", previous, had)
			_ = os.RemoveAll(dir)
			return func() {}, err
		}
	}
	if filepath.Clean(os.TempDir()) != filepath.Clean(tmp) {
		restoreTemp()
		restoreEnv("GIT_CONFIG_GLOBAL", previous, had)
		_ = os.RemoveAll(dir)
		return func() {}, fmt.Errorf("testgit: the temporary directory is %s, not the isolated %s", os.TempDir(), tmp)
	}
	// The cleanup gives back the configuration it replaced, so nothing
	// after it points at the removed file (batch round 28,
	// N5-ConfigCleanup).
	return func() {
		if os.Getenv("GIT_CONFIG_GLOBAL") == path {
			restoreEnv("GIT_CONFIG_GLOBAL", previous, had)
		}
		restoreTemp()
		removeTree(dir)
	}, nil
}

// tempVariables are the variables os.TempDir reads on some platform.
var tempVariables = []string{"TMPDIR", "TMP", "TEMP"}

// restoreEnv sets name back to previous, or unsets it when it was not set.
func restoreEnv(name, previous string, had bool) {
	if had {
		_ = os.Setenv(name, previous)
	} else {
		_ = os.Unsetenv(name)
	}
}

// removeTree removes dir, also when a test left a directory in it without
// write permission (a read-only fixture or module cache): those are made
// writable and the removal is tried again. Links are not followed.
func removeTree(dir string) {
	if os.RemoveAll(dir) == nil {
		return
	}
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(path, 0o700)
		}
		return nil
	})
	_ = os.RemoveAll(dir)
}

// SkipUnlessModesBind skips a test that makes a file or directory
// inaccessible by its mode where the process ignores modes, as root with
// CAP_DAC_OVERRIDE does in a container. It asks the filesystem and not the
// user id: root without that capability still runs the test.
func SkipUnlessModesBind(t interface {
	Helper()
	TempDir() string
	Fatal(...any)
	Skip(...any)
}) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "unreadable")
	if err := os.WriteFile(path, nil, 0); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Open(path); err == nil {
		_ = f.Close()
		t.Skip("this process ignores file modes (root in a container); run it as an unprivileged user")
	}
}
