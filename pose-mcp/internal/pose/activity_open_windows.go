//go:build windows

package pose

import "os"

// openActivityFile: Windows has no FIFOs on the filesystem path; the
// regular-file check after the open still applies.
func openActivityFile(path string, flag int, perm os.FileMode) (*os.File, error) {
	return os.OpenFile(path, flag, perm)
}
