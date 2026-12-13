//go:build !linux && !darwin && !windows

package cli

import "os"

// renameNoReplaceAtomic has no confined exclusive step on this platform:
// a file is not moved by path, since a linked parent could redirect it
// (batch round 34, relocation N162).
func renameNoReplaceAtomic(project *os.Root, from, to string) (bool, error) {
	return false, nil
}
