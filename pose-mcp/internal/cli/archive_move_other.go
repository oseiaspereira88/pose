//go:build !linux && !darwin && !windows

package cli

import "os"

// archiveMove is a move of one knowledge file and its undo.
type archiveMove struct {
	undo       func() error
	release    func()
	digest     string
	stillMoved func() error
	held       func() error
	landed     func() string
}

// moveArchive is the portable move: the parents were checked before it and
// are checked again after it.
func moveArchive(project *os.Root, from, to string) (archiveMove, error) {
	return portableArchiveMove(project, from, to)
}
