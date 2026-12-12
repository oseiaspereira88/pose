//go:build !linux

package pose

import "os"

// openInstanceDirByDescriptor is not available here: the directory is
// opened by name, each component checked and compared after its opening.
func openInstanceDirByDescriptor(projectRoot, clean string, create bool) (*os.Root, bool, error) {
	return nil, false, nil
}
