//go:build windows

package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"golang.org/x/sys/windows"
)

// renameExclusivePath moves from to to in one step that fails on an
// occupied destination: MoveFileEx without MOVEFILE_REPLACE_EXISTING
// (batch round 33, N1503 and N1504).
func renameExclusivePath(from, to string) (handled bool, err error) {
	f, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return true, err
	}
	t, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return true, err
	}
	err = windows.MoveFileEx(f, t, 0)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, windows.ERROR_ALREADY_EXISTS), errors.Is(err, windows.ERROR_FILE_EXISTS):
		return true, fmt.Errorf("%s already exists; nothing was moved over it: %w", to, fs.ErrExist)
	}
	return true, &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
}
