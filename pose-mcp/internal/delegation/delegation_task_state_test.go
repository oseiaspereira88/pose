//go:build !windows

package delegation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// spec pose-delegation-task-detach-and-state R5: a relative XDG_STATE_HOME is
// ignored for the platform default; an absolute one is the base.
func TestTaskStateBaseTakesOnlyAnAbsoluteXDGStateHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", "relative/state")
	if base, err := taskStateBase(); err != nil || base != filepath.Join(home, ".local", "state") {
		t.Fatalf("relative XDG_STATE_HOME: %q %v", base, err)
	}
	abs := t.TempDir()
	t.Setenv("XDG_STATE_HOME", abs)
	if base, err := taskStateBase(); err != nil || base != abs {
		t.Fatalf("absolute XDG_STATE_HOME: %q %v", base, err)
	}
}

// R6, D2: a base reached through the person's own link is accepted and
// resolved; a base or an ancestor another user can write is refused, unless
// sticky.
func TestTaskStateDirTrustsOnlyAPrivateBase(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", link)
	dir, err := TaskStateDir(root, true)
	resolved, _ := filepath.EvalSymlinks(real)
	if err != nil || !strings.HasPrefix(dir, filepath.Join(resolved, "pose", "delegate")) {
		t.Fatalf("a linked base: %q %v", dir, err)
	}
	open := filepath.Join(t.TempDir(), "open")
	base := filepath.Join(open, "state")
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(open, 0o777); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", base)
	if _, err := TaskStateDir(root, true); err == nil || !strings.Contains(err.Error(), open) {
		t.Fatalf("a group-writable ancestor: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(base, "pose")); err == nil {
		t.Fatal("a refused base was written under")
	}
	if err := os.Chmod(open, 0o777|os.ModeSticky); err != nil {
		t.Fatal(err)
	}
	if _, err := TaskStateDir(root, true); err != nil {
		t.Fatalf("a sticky ancestor: %v", err)
	}
	if err := os.Chmod(base, 0o770); err != nil {
		t.Fatal(err)
	}
	if _, err := TaskStateDir(root, false); err == nil || !strings.Contains(err.Error(), base) {
		t.Fatalf("a group-writable base was read: %v", err)
	}
}

// R6, R7: a base or an ancestor of another user is refused and one of root is
// accepted; a component POSE makes is refused when root or another user owns
// it.
func TestTaskStateDirRefusesAnotherUsersDirectory(t *testing.T) {
	root := t.TempDir()
	parent := t.TempDir()
	base := filepath.Join(parent, "state")
	if err := os.Mkdir(base, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", base)
	saved := taskStateOwner
	defer func() { taskStateOwner = saved }()
	owned := func(name string, user, byRoot bool) {
		taskStateOwner = func(info os.FileInfo) (bool, bool) {
			if info.Name() == name {
				return user, byRoot
			}
			return saved(info)
		}
	}
	if _, err := TaskStateDir(root, true); err != nil {
		t.Fatalf("baseline: %v", err)
	}
	owned(filepath.Base(parent), false, false)
	if _, err := TaskStateDir(root, true); err == nil || !strings.Contains(err.Error(), parent) || !strings.Contains(err.Error(), "another user") {
		t.Fatalf("an ancestor of another user: %v", err)
	}
	owned("state", false, false)
	if _, err := TaskStateDir(root, false); err == nil || !strings.Contains(err.Error(), base) {
		t.Fatalf("a base of another user: %v", err)
	}
	owned(filepath.Base(parent), false, true)
	if _, err := TaskStateDir(root, true); err != nil {
		t.Fatalf("an ancestor of root: %v", err)
	}
	for _, name := range []string{"pose", "delegate"} {
		for _, byRoot := range []bool{false, true} {
			owned(name, false, byRoot)
			if _, err := TaskStateDir(root, true); err == nil || !strings.Contains(err.Error(), "belongs to another user") {
				t.Fatalf("a %s component of another user (root %v): %v", name, byRoot, err)
			}
		}
	}
}
