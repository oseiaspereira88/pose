package pose

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/delegation"
)

// No path from private state belongs in a public error or bundle.
var errReviewPrivate = errors.New("pose: private review state unavailable: check ownership, permissions, links and Git exclusions")

func privateReviewAccess(info os.FileInfo, mode os.FileMode) bool {
	owner, _ := delegation.StateDirOwner(info)
	return owner && (runtime.GOOS == "windows" || info.Mode().Perm() == mode) && (info.IsDir() || !extraHardLinks(info))
}

// openPrivateReviewRoot never changes permissions on a pre-existing object.
// All session I/O stays bound to this checked directory.
func openPrivateReviewRoot(root string, create bool) (*os.Root, error) {
	if create {
		parent, err := OpenInstanceDir(root, storageRoot, true)
		if err != nil {
			return nil, errReviewPrivate
		}
		err = parent.Mkdir("review-private", 0700)
		parent.Close()
		if err != nil && !errors.Is(err, os.ErrExist) {
			return nil, errReviewPrivate
		}
	}
	dir, err := OpenInstanceDir(root, reviewPrivateDir, false)
	if err != nil {
		if !create && errors.Is(err, os.ErrNotExist) {
			return nil, os.ErrNotExist
		}
		return nil, errReviewPrivate
	}
	info, err := dir.Stat(".")
	if err != nil || !privateReviewAccess(info, 0700) || !privateReviewIgnore(dir, create) {
		dir.Close()
		return nil, errReviewPrivate
	}
	return dir, nil
}

// Ignore even the rule itself. Only create a missing rule, never replace a
// conflicting one. A concurrent creator must have written the exact rule.
func privateReviewIgnore(dir *os.Root, create bool) bool {
	const name = ".gitignore"
	raw, info, exists, err := ReadRegularIn(dir, name, 2)
	if err == nil && !exists && create {
		err = PublishInExpecting(dir, name, []byte("*\n"), 0600, PublishExpectation{Mode: ExpectAbsent})
		if err != nil && !errors.Is(err, ErrPublishConflict) {
			return false
		}
		raw, info, exists, err = ReadRegularIn(dir, name, 2)
	}
	return err == nil && exists && privateReviewAccess(info, 0600) && string(raw) == "*\n"
}

func privateReviewSubdir(root, rel string, create bool) (string, error) {
	name := strings.TrimPrefix(rel, reviewPrivateDir+"/")
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		return "", errReviewPrivate
	}
	if create && !privateReviewUntracked(root) {
		return "", errReviewPrivate
	}
	dir, err := openPrivateReviewRoot(root, create)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	if create {
		if err := dir.Mkdir(name, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return "", errReviewPrivate
		}
	}
	info, err := dir.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return "", os.ErrNotExist
	}
	if err != nil || !info.IsDir() {
		return "", errReviewPrivate
	}
	owner, _ := delegation.StateDirOwner(info)
	// Older subdirectories can be 0755 behind the owner-only root.
	if !owner || runtime.GOOS != "windows" && info.Mode().Perm()&0022 != 0 {
		return "", errReviewPrivate
	}
	return filepath.Join(root, rel), nil
}

func privateReviewUntracked(root string) bool {
	if _, err := os.Lstat(filepath.Join(root, ".git")); errors.Is(err, os.ErrNotExist) {
		return true
	} else if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	names, err := storageGitRead(ctx, root, "ls-files", "-z", "--", reviewPrivateDir, InstanceRel(root, "private-evidence"))
	return err == nil && len(names) == 0
}

func privateReviewSession(dir *os.Root, name string, value []byte) ([]byte, error) {
	if value != nil {
		err := PublishInExpecting(dir, name, value, 0600, PublishExpectation{Mode: ExpectAbsent})
		if err != nil && !errors.Is(err, ErrPublishConflict) {
			return nil, errReviewPrivate
		}
	}
	raw, info, exists, err := ReadRegularIn(dir, name, 2048)
	if err != nil || !exists || !privateReviewAccess(info, 0600) || value != nil && !bytes.Equal(raw, value) {
		return nil, errReviewPrivate
	}
	return raw, nil
}

func privateReviewPath(layout int, name string) bool {
	if !strings.HasPrefix(name, storageRoot+"/") {
		return false
	}
	kind, _ := storageTarget(layout, name)
	return kind.Family == "private"
}
