//go:build windows

package cli

import (
	"fmt"
	"os"
	"path"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// archiveMove is a move of one knowledge file and its undo.
type archiveMove struct {
	// unguard removes the purge guard the move wrote, through the
	// directory it moved into (batch round 42, knowledge Guard12).
	unguard    func() error
	undo       func() error
	release    func()
	digest     string
	stillMoved func() error
	held       func() error
	landed     func() string
	// keep renames the moved object, still at the destination, to a name
	// beside it no purge takes, through the directory the move reached,
	// and checks it is that object there (batch round 43, knowledge
	// Rotate13).
	keep func(kept string) error
}

// moveArchive is the portable move with both parents held open without
// sharing their deletion: Windows then refuses to rename or remove either
// directory until release, so the checks and the undo by name reach the
// directories the move did (batch round 39, knowledge Windows9).
func moveArchive(project *os.Root, from, to, guard string) (archiveMove, error) {
	unhold, err := holdArchiveParents(project.Name(), path.Dir(from), path.Dir(to))
	if err != nil {
		return archiveMove{}, err
	}
	m, err := portableArchiveMove(project, from, to, guard)
	if m.undo == nil {
		unhold()
		return m, err
	}
	release := m.release
	m.release = func() {
		if release != nil {
			release()
		}
		unhold()
	}
	return m, err
}

// holdArchiveParents opens each directory under root, never through a
// reparse point, sharing reads and writes but not deletion.
func holdArchiveParents(root string, dirs ...string) (func(), error) {
	var handles []windows.Handle
	unhold := func() {
		for _, h := range handles {
			windows.CloseHandle(h)
		}
	}
	for _, dir := range dirs {
		name, err := windows.UTF16PtrFromString(filepath.Join(root, filepath.FromSlash(dir)))
		if err != nil {
			unhold()
			return nil, err
		}
		h, err := windows.CreateFile(name, windows.FILE_LIST_DIRECTORY, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
		if err != nil {
			unhold()
			return nil, fmt.Errorf("the directory %s cannot be held through the move: %w", dir, err)
		}
		handles = append(handles, h)
		var info windows.ByHandleFileInformation
		if err := windows.GetFileInformationByHandle(h, &info); err != nil {
			unhold()
			return nil, err
		}
		if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
			unhold()
			return nil, fmt.Errorf("the directory %s is a link or not a directory; nothing was moved", dir)
		}
	}
	return unhold, nil
}
