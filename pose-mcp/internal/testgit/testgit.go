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
// signing, aliases) out of tests, which CI runners already lack.
package testgit

import (
	"os"
	"path/filepath"
)

const config = `[maintenance]
	auto = false
[gc]
	auto = 0
	autoDetach = false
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
// drops the variables that point git at another repository, and returns a
// function that removes the config. Call it from TestMain before m.Run.
func Isolate() (func(), error) {
	for _, name := range repositoryVariables {
		if err := os.Unsetenv(name); err != nil {
			return func() {}, err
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
	// The cleanup gives back the configuration it replaced, so nothing
	// after it points at the removed file (batch round 28,
	// N5-ConfigCleanup).
	return func() {
		if os.Getenv("GIT_CONFIG_GLOBAL") == path {
			if had {
				_ = os.Setenv("GIT_CONFIG_GLOBAL", previous)
			} else {
				_ = os.Unsetenv("GIT_CONFIG_GLOBAL")
			}
		}
		_ = os.RemoveAll(dir)
	}, nil
}
