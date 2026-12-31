package pose

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func installProof(src *os.Root, name string, dst *os.Root, base string) error {
	from, err := windows.UTF16PtrFromString(filepath.Join(src.Name(), name))
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(filepath.Join(dst.Name(), base))
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_WRITE_THROUGH)
}
