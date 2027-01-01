package delegation

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// taskStateBase is the user's state directory: XDG_STATE_HOME when it is an
// absolute path, as the XDG Base Directory specification requires, else the
// platform default (spec pose-delegation-task-detach-and-state R5).
func taskStateBase() (string, error) {
	if base := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(base) {
		return base, nil
	}
	if runtime.GOOS == "windows" {
		if base := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(base) {
			return base, nil
		}
	} else if home, err := os.UserHomeDir(); err == nil && filepath.IsAbs(home) {
		return filepath.Join(home, ".local", "state"), nil
	}
	return "", fmt.Errorf("pose: no state directory: set XDG_STATE_HOME to an absolute path, or HOME")
}

// TaskStateDir is where the runs of a project live without --record: under
// the user's state directory, one directory per project root (D1). The base
// is the person's own and may be reached through links; it is resolved once,
// and it and every ancestor must be a directory no other user can rewrite
// (R6). The directories POSE makes below it are real, owner-only and the
// user's (R7). The project is named by its resolved root, so every spelling
// of the same project — a link, the detached run's pinned root — keeps one
// history (review round 4, F2F3-R4-01).
func TaskStateDir(root string, create bool) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	return TaskStateDirFor(abs, create)
}

// LegacyTaskStateDirs are where tasks recorded under a spelling of the root
// that is not its resolved path were kept before the history was keyed by
// the resolved root — the store's own spelling and DetachedCallerRoot. They are read, never written; each comes with the error
// that kept it from being read.
func LegacyTaskStateDirs(root string) (dirs []string, errs []error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, nil
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, nil
	}
	seen := map[string]bool{resolved: true}
	for _, spelling := range []string{abs, DetachedCallerRoot} {
		if spelling == "" || !filepath.IsAbs(spelling) || seen[spelling] {
			continue
		}
		// A spelling counts only for this project: one that resolves to
		// another root, or to nothing, names another history (F2F3-R6-01).
		if same, err := filepath.EvalSymlinks(spelling); err != nil || same != resolved {
			continue
		}
		seen[spelling] = true
		dir, err := TaskStateDirFor(filepath.Clean(spelling), false)
		dirs, errs = append(dirs, dir), append(errs, err)
	}
	return dirs, errs
}

func TaskStateDirFor(abs string, create bool) (string, error) {
	base, err := taskStateBase()
	if err != nil {
		return "", err
	}
	if create {
		if err := os.MkdirAll(base, 0700); err != nil {
			return "", err
		}
	}
	resolved, err := filepath.EvalSymlinks(base)
	if err != nil {
		return "", err
	}
	if err := TrustedStateAncestors(resolved, "set XDG_STATE_HOME to a private directory of yours"); err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(abs))
	dir := resolved
	for _, name := range []string{"pose", "delegate", hex.EncodeToString(sum[:])[:16]} {
		dir = filepath.Join(dir, name)
		if create {
			if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
				return "", err
			}
		}
		if err := PrivateStateComponent(dir); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// TrustedStateAncestors checks a resolved directory and every directory above
// it: each must belong to the user or root and be writable by no group or
// other user unless sticky, so no other user can rename what is below (R6).
func TrustedStateAncestors(resolved, remedy string) error {
	for dir := resolved; ; dir = filepath.Dir(dir) {
		info, err := os.Lstat(dir)
		if err != nil {
			return err
		}
		user, byRoot := taskStateOwner(info)
		switch {
		case !info.IsDir():
			return fmt.Errorf("pose: %s is not a directory", dir)
		case !user && !byRoot:
			return fmt.Errorf("pose: %s belongs to another user; %s", dir, remedy)
		case stateDirWritableByOthers(info, true):
			return fmt.Errorf("pose: another user can write %s; remove its group and other write permission, or %s", dir, remedy)
		}
		if filepath.Dir(dir) == dir {
			return nil
		}
	}
}

// PrivateStateComponent checks a directory POSE keeps private: a real
// directory of the user's that no group or other user can write (R7).
func PrivateStateComponent(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	user, _ := taskStateOwner(info)
	switch {
	case !info.IsDir(): // Lstat: a link is not a directory
		return fmt.Errorf("pose: %s is not a private directory", dir)
	case !user:
		return fmt.Errorf("pose: %s belongs to another user", dir)
	case stateDirWritableByOthers(info, false):
		return fmt.Errorf("pose: another user can write %s; remove its group and other write permission", dir)
	}
	return nil
}
