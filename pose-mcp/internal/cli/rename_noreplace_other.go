//go:build !linux

package cli

import "os"

// renameNoReplaceAtomic has no one-step form here: the move links and
// removes, or claims a directory, as renameNoReplace describes.
func renameNoReplaceAtomic(*os.Root, string, string) (bool, error) { return false, nil }
