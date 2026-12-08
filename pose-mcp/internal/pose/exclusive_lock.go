package pose

import (
	"os"
	"path/filepath"
)

// LockExclusive takes a non-blocking exclusive lock on path, creating it and
// its directory. The lock goes with the process, so a crash leaves nothing
// to clean up. Platforms without file locks refuse.
func LockExclusive(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	release, err := lockSpecTransferFile(file)
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return func() { release(); _ = file.Close() }, nil
}
