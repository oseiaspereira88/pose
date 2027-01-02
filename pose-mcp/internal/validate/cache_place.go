package validate

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// CacheDir is where whole, clean runs are kept: in the
// repository's common Git directory, shared by its worktrees and never
// committed.
func (c Checkout) CacheDir() (string, error) {
	out, err := c.Processes.Output(c.Git("-C", c.Root, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	if err != nil {
		return "", err
	}
	return filepath.Join(GitLine(out), "pose-validations"), nil
}

// GitLine is a one-line Git answer without its line ending only: a
// path may end in spaces, and trimming them would name a sibling (batch
// round 33, Common5).
// Git ends its answer with LF on every platform but Windows, where a CR
// may precede it; a path of its own may end in a carriage return on Unix,
// which is kept, or it would name a sibling (batch round 34, prepare N602).
func GitLine(out []byte) string {
	line := strings.TrimSuffix(string(out), "\n")
	if runtime.GOOS == "windows" {
		line = strings.TrimSuffix(line, "\r")
	}
	return line
}

// OpenCache opens the cache directory as a root, creating
// it when asked; a directory that is a link is not the cache. The directory
// opened must be the one checked: OpenRoot follows a link, so a swap between
// the check and the opening is refused (batch round 31, Dir3). A project
// below the Git top keeps its runs apart, keyed by its path from the top,
// which every worktree shares: the relative check ids of sub/ are not those
// of the repository's top (batch round 31, Root3).
func (c Checkout) OpenCache(create bool) (*os.Root, error) {
	dir, err := c.CacheDir()
	if err != nil {
		return nil, err
	}
	prefix, err := c.Processes.Output(c.Git("-C", c.Root, "rev-parse", "--show-prefix"))
	if err != nil {
		return nil, err
	}
	if create {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	cache, err := openCheckedDir(dir, nil, "")
	if err != nil {
		return nil, err
	}
	sub := PrefixKey(prefix)
	if sub == "" {
		return cache, nil
	}
	sum := sha256.Sum256([]byte(sub))
	name := "p-" + hex.EncodeToString(sum[:8])
	if create {
		if err := cache.Mkdir(name, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			cache.Close()
			return nil, err
		}
	}
	defer cache.Close()
	return openCheckedDir(name, cache, name)
}

// PrefixKey is the subdirectory git rev-parse --show-prefix printed,
// without its trailing slash: only Git's line terminator is stripped, so a
// directory named with spaces keeps its own key and never shares the
// top-level one (batch round 32, Prefix4).
func PrefixKey(out []byte) string {
	p := strings.TrimSuffix(string(out), "\n")
	p = strings.TrimSuffix(p, "\r")
	return strings.TrimSuffix(p, "/")
}

// openCheckedDir opens dir (in parent when given) as a root only when it is
// a directory, not a link, and the directory opened is the one checked.
func openCheckedDir(dir string, parent *os.Root, name string) (*os.Root, error) {
	var info fs.FileInfo
	var err error
	if parent != nil {
		info, err = parent.Lstat(name)
	} else {
		info, err = os.Lstat(dir)
	}
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("the validation cache is not a directory")
	}
	if BetweenCacheCheckAndOpen != nil {
		BetweenCacheCheckAndOpen()
	}
	var opened *os.Root
	if parent != nil {
		opened, err = parent.OpenRoot(name)
	} else {
		opened, err = os.OpenRoot(dir)
	}
	if err != nil {
		return nil, err
	}
	if now, err := opened.Stat("."); err != nil || !os.SameFile(info, now) {
		opened.Close()
		return nil, fmt.Errorf("the validation cache changed while it was opened")
	}
	return opened, nil
}

// BetweenCacheCheckAndOpen lets a test act between a cache directory's
// check and its opening.
var BetweenCacheCheckAndOpen func()

// validationCarryOrderSuffix names the cache's publication order, oldest
// first, beside its lock; the cache bounds it.
const (
	validationCarryOrderSuffix = ".order"
)

// orderPath is the publication order file of root's
// project cache, beside the shared cache lock.
func (c Checkout) orderPath(common string) (string, error) {
	prefix, err := c.Processes.Output(c.Git("-C", c.Root, "rev-parse", "--show-prefix"))
	if err != nil {
		return "", err
	}
	sub := PrefixKey(prefix)
	if sub == "" {
		return common + validationCarryOrderSuffix, nil
	}
	sum := sha256.Sum256([]byte(sub))
	return common + ".p-" + hex.EncodeToString(sum[:8]) + validationCarryOrderSuffix, nil
}

// parentDistance is the length of the shortest parent path from HEAD
// back to head, the nearest-ancestor measure: rev-list --count counts every
// commit of the range, so at a merge a grandparent on a short side could
// outrank a parent on a long one (batch round 32, Distance4).
func (c Checkout) parentDistance(head string) (int, bool) {
	top, err := c.Processes.Output(c.Git("-C", c.Root, "rev-parse", "HEAD"))
	if err != nil {
		return 0, false
	}
	start := strings.TrimSpace(string(top))
	if start == head {
		return 0, true
	}
	out, err := c.Processes.Output(c.Git("-C", c.Root, "rev-list", "--parents", "--ancestry-path", head+"..HEAD"))
	if err != nil {
		return 0, false
	}
	return ParentDistance(start, head, out)
}
