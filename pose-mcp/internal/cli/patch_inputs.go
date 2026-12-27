package cli

import (
	"errors"
	"fmt"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// This marker only allows the fast path under a currently safe guard.
// Old show/3 labels predate the unsafe-rendering fix and need verification.
const guardedPatchOrigin = "guarded-v1"

// Derive the endpoints from the actual ordered trailer list. A self-consistent
// ID and recorded range alone cannot identify the set the index would build.
func boundTrailerRecords(files posemodel.Files, root string, sets []posemodel.ChangeSet, lists map[string][]string) []posemodel.ChangeSet {
	var bound []posemodel.ChangeSet
	parents := map[string]string{}
	for _, set := range sets {
		list := lists[set.Spec]
		if len(list) == 0 || set.Selector != "trailers:"+set.Spec || !slices.Equal(list, set.Commits) || set.ResolvedHead != list[len(list)-1] {
			continue
		}
		first := list[0]
		parent, known := parents[first]
		if !known {
			var err error
			parent, err = resolveGitRevisionWithFiles(files, root, first+"^")
			if err != nil {
				isRoot, e := commitHasNoParentIn(posemodel.FilesOrNative(files), root, first)
				if e != nil || !isRoot {
					continue
				}
				parent = posemodel.GitEmptyTree(first)
			}
			parents[first] = parent
		}
		if set.ResolvedBase == parent {
			bound = append(bound, set)
		}
	}
	return bound
}

// Every external source disallows reuse. A fresh render must also reject
// transient changes: even a vanished parent leaves its nearest existing
// ancestor changed. Read host metadata independently of a memoized view.
func patchAttributeWitness(root string) (string, error) {
	var paths []string
	for _, args := range [][]string{{"rev-parse", "--path-format=absolute", "--git-path", "info/attributes"}, {"var", "GIT_ATTR_GLOBAL"}, {"var", "GIT_ATTR_SYSTEM"}, {"config", "--path", "--get", "core.attributesfile"}} {
		if args[1] == "GIT_ATTR_SYSTEM" && gitEnvTrue(os.Getenv("GIT_ATTR_NOSYSTEM")) {
			continue
		}
		out, err := gitOutputBounded(root, 16384, args...)
		if err == nil && len(out) > 0 {
			paths = append(paths, strings.TrimSuffix(string(out), "\n"))
			continue
		}
		if args[1] == "GIT_ATTR_GLOBAL" {
			xdg := os.Getenv("XDG_CONFIG_HOME")
			if xdg == "" {
				home, e := os.UserHomeDir()
				if e != nil {
					return "", e
				}
				xdg = filepath.Join(home, ".config")
			}
			paths = append(paths, filepath.Join(xdg, "git", "attributes"))
		} else if args[1] == "GIT_ATTR_SYSTEM" {
			paths = append(paths, "/etc/gitattributes")
		}
	}
	var b strings.Builder
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, p)
		}
		fmt.Fprintf(&b, "%q ", p)
		for {
			info, err := os.Lstat(p)
			if errors.Is(err, fs.ErrNotExist) && filepath.Dir(p) != p {
				p = filepath.Dir(p)
				continue
			}
			if err != nil {
				return "", err
			}
			fmt.Fprintf(&b, "%q %v %d %d\n", p, info.Mode(), info.Size(), info.ModTime().UnixNano())
			if info.Mode()&os.ModeSymlink != 0 {
				resolved, e := filepath.EvalSymlinks(p)
				if e != nil {
					return "", e
				}
				info, e = os.Stat(resolved)
				if e != nil {
					return "", e
				}
				fmt.Fprintf(&b, "%q %d %d\n", resolved, info.Size(), info.ModTime().UnixNano())
			}
			break
		}
	}
	return b.String(), nil
}
func capturePatchWitness(root string) func() error {
	before, err := patchAttributeWitness(root)
	return func() error {
		if err != nil {
			return err
		}
		after, e := patchAttributeWitness(root)
		if e != nil {
			return e
		}
		if before != after {
			return fmt.Errorf("Git inputs changed during artifact collection: attribute source or its parent changed; retry")
		}
		return nil
	}
}
