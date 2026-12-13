//go:build !linux

package cli

import (
	"os"
	"path/filepath"
)

// renameNoReplaceAtomic moves from to to inside project in one exclusive
// step where the platform has one (batch round 33, N1503).
func renameNoReplaceAtomic(project *os.Root, from, to string) (bool, error) {
	return renameExclusivePath(filepath.Join(project.Name(), from), filepath.Join(project.Name(), to))
}
