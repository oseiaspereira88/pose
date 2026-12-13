//go:build windows

package cli

import (
	"fmt"
	"os"
	"path/filepath"
)

// renameNoReplaceAtomic refuses the move on Windows: its moves go by path,
// so a directory on the way replaced by a link or a junction between any
// check and the move can take it outside the project, and a check after
// it, or a move back by name, cannot undo that (batch round 35, relocation
// Win17). The file is left where it is, for the operator to move by hand.
func renameNoReplaceAtomic(project *os.Root, from, to string) (bool, error) {
	return true, fmt.Errorf("%s: Windows cannot confine this move to the project's directories; nothing was moved: move it to %s by hand", filepath.ToSlash(from), filepath.ToSlash(to))
}
