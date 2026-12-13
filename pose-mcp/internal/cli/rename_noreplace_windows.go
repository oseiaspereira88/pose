//go:build windows

package cli

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// renameNoReplaceAtomic moves from to to by path, which Windows offers
// without descriptors for a parent: a parent that is a link or a junction is
// refused before the move, and a destination the project no longer reaches
// as the moved file after it is moved back (batch round 34, relocation
// N162).
func renameNoReplaceAtomic(project *os.Root, from, to string) (bool, error) {
	for _, rel := range []string{path.Dir(from), path.Dir(to)} {
		if linked := linkedComponent(project.Name(), rel); linked != "" {
			return true, fmt.Errorf("its directory %s is a link or cannot be read; nothing was moved", linked)
		}
	}
	source, err := project.Lstat(from)
	if err != nil {
		return true, err
	}
	handled, err := renameExclusivePath(filepath.Join(project.Name(), filepath.FromSlash(from)), filepath.Join(project.Name(), filepath.FromSlash(to)))
	if !handled || err != nil {
		return handled, err
	}
	if moved, err := project.Lstat(to); err != nil || !os.SameFile(moved, source) {
		if _, back := renameExclusivePath(filepath.Join(project.Name(), filepath.FromSlash(to)), filepath.Join(project.Name(), filepath.FromSlash(from))); back != nil {
			return true, fmt.Errorf("%s was moved outside the project's directories and could not be moved back: %v", from, back)
		}
		return true, fmt.Errorf("%s: a directory on the way changed during the move, which was undone", from)
	}
	return true, nil
}

// linkedComponent is the first component of rel below root that is a link
// or a junction, or cannot be read.
func linkedComponent(root, rel string) string {
	current := root
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == "" || part == "." {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
			return current
		}
	}
	return ""
}
