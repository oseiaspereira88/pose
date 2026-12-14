//go:build windows

package cli

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// renameNoReplaceAtomic moves from to to inside project through handles:
// both parent directories are opened through the project's root, which
// refuses a link or a junction that leaves it, the source is opened
// relative to its parent without following a link at its name, and the
// rename names the destination relative to its parent's handle and never
// replaces what is there. A directory on the way swapped after the parents
// were opened cannot take the move elsewhere (batch round 35, relocation
// Win17; round 36, Win18 and knowledge Windows6).
func renameNoReplaceAtomic(project *os.Root, from, to string) (bool, error) {
	from, to = filepath.ToSlash(from), filepath.ToSlash(to)
	srcDir, err := project.Open(path.Dir(from))
	if err != nil {
		return true, fmt.Errorf("the directory of %s cannot be opened inside the project: %w", from, err)
	}
	defer srcDir.Close()
	dstDir, err := project.Open(path.Dir(to))
	if err != nil {
		return true, fmt.Errorf("the directory of %s cannot be opened inside the project: %w", to, err)
	}
	defer dstDir.Close()
	name, err := windows.NewNTUnicodeString(path.Base(from))
	if err != nil {
		return true, err
	}
	oa := &windows.OBJECT_ATTRIBUTES{
		RootDirectory: windows.Handle(srcDir.Fd()),
		ObjectName:    name,
	}
	oa.Length = uint32(unsafe.Sizeof(*oa))
	var source windows.Handle
	var iosb windows.IO_STATUS_BLOCK
	if err := windows.NtCreateFile(&source, windows.DELETE|windows.SYNCHRONIZE|windows.FILE_READ_ATTRIBUTES, oa, &iosb, nil, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN,
		windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0); err != nil {
		return true, fmt.Errorf("%s cannot be opened for the move: %w", from, ntError(err))
	}
	defer windows.CloseHandle(source)
	target, err := windows.UTF16FromString(path.Base(to))
	if err != nil {
		return true, err
	}
	nameBytes := (len(target) - 1) * 2
	var info fileRenameInformation
	buffer := make([]byte, int(unsafe.Offsetof(info.FileName))+nameBytes+2)
	rename := (*fileRenameInformation)(unsafe.Pointer(&buffer[0]))
	rename.ReplaceIfExists = 0
	rename.RootDirectory = windows.Handle(dstDir.Fd())
	rename.FileNameLength = uint32(nameBytes)
	copy(unsafe.Slice(&rename.FileName[0], len(target)), target)
	if err := windows.NtSetInformationFile(source, &iosb, &buffer[0], uint32(len(buffer)), windows.FileRenameInformation); err != nil {
		err = ntError(err)
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_FILE_EXISTS) {
			return true, fmt.Errorf("%s: %w", to, os.ErrExist)
		}
		return true, fmt.Errorf("%s could not be moved to %s: %w", from, to, err)
	}
	return true, nil
}

// fileRenameInformation is FILE_RENAME_INFORMATION.
type fileRenameInformation struct {
	ReplaceIfExists uint32
	RootDirectory   windows.Handle
	FileNameLength  uint32
	FileName        [1]uint16
}

// ntError gives an NTSTATUS its Win32 error.
func ntError(err error) error {
	var status windows.NTStatus
	if errors.As(err, &status) {
		return status.Errno()
	}
	return err
}
