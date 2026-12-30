package federation

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/harne8/pose-mcp/internal/core"
)

func transferError(code string) error { return fmt.Errorf("spec-transfer: %s", code) }

// LockRoots validates each project directory before opening its authority
// lock. Always acquire in canonical path order and unwind in reverse order.
func LockRoots(paths []string, within func(string, string) bool, acquire func(*os.File) (func(), error)) (func(), error) {
	unique := map[string]bool{}
	for _, path := range paths {
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, transferError("lock-unavailable")
		}
		unique[filepath.Clean(abs)] = true
	}
	roots := make([]string, 0, len(unique))
	for root := range unique {
		roots = append(roots, root)
	}
	sort.Strings(roots)
	files := []*os.File{}
	unlockers := []func(){}
	cleanup := func() {
		for i := len(unlockers) - 1; i >= 0; i-- {
			unlockers[i]()
		}
		for i := len(files) - 1; i >= 0; i-- {
			_ = files[i].Close()
		}
	}
	for _, root := range roots {
		poseDir := filepath.Join(root, core.InstanceDirectory)
		info, err := os.Lstat(poseDir)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !within(root, poseDir) {
			cleanup()
			return nil, transferError("path-escape")
		}
		transfersDir := filepath.Join(poseDir, "transfers")
		if info, err := os.Lstat(transfersDir); err == nil && (info.Mode()&os.ModeSymlink != 0 || !info.IsDir() || !within(root, transfersDir)) {
			cleanup()
			return nil, transferError("path-escape")
		}
		lockPath := filepath.Join(transfersDir, ".authority-transfer.lock")
		file, err := OpenLock(transfersDir)

		if err != nil {
			cleanup()
			return nil, transferError("lock-unavailable")
		}
		if info, err := os.Lstat(lockPath); err != nil || info.Mode()&os.ModeSymlink != 0 || !within(root, lockPath) {
			_ = file.Close()
			cleanup()
			return nil, transferError("path-escape")
		}
		files = append(files, file)
		unlock, err := acquire(file)
		if err != nil {
			cleanup()
			return nil, transferError("concurrent-transfer")
		}
		unlockers = append(unlockers, unlock)
	}
	return cleanup, nil
}

type Target struct{ Root, Slug string }

func LockSpecs(refs []Target, acquire func(string, string) (func(), error)) (func(), error) {
	var targets []Target
	for _, ref := range refs {
		abs, err := filepath.Abs(ref.Root)
		if err != nil {
			return nil, transferError("lock-unavailable")
		}
		t := Target{filepath.Clean(abs), ref.Slug}
		duplicate := false
		for _, seen := range targets {
			duplicate = duplicate || seen == t
		}
		if !duplicate {
			targets = append(targets, t)
		}
	}
	sort.Slice(targets, func(i, j int) bool {
		if targets[i].Root != targets[j].Root {
			return targets[i].Root < targets[j].Root
		}
		return targets[i].Slug < targets[j].Slug
	})
	var unlocks []func()
	release := func() {
		for i := len(unlocks) - 1; i >= 0; i-- {
			unlocks[i]()
		}
	}
	for _, t := range targets {

		unlock, err := acquire(t.Root, t.Slug)
		if err != nil {
			release()
			return nil, err
		}
		unlocks = append(unlocks, unlock)
	}
	return release, nil
}
