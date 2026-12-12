//go:build !linux && !darwin

package pose

import "io/fs"

// inventoryChangeTime is not read here: the key keeps the identity, size,
// time and mode alone.
func inventoryChangeTime(fs.FileInfo) (int64, bool) { return 0, false }
