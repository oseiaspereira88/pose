//go:build !linux

package pose

import "os"

// This platform always uses named traversal.
func createInstanceDirAt(int, string) error { return os.ErrInvalid }

// openInstanceDirByDescriptor is not available here: the directory is
// opened by name, each component checked and compared after its opening.
func openInstanceDirByDescriptor(projectRoot, clean string, create *instanceCreators) (*os.Root, bool, error) {
	return nil, false, nil
}
