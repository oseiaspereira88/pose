//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !solaris && !illumos && !dragonfly

package pose

import "io/fs"

// inventoryChangeTime is not read here: without a status-change time no
// transcript object key is made, so no verdict is reused for the object
// (batch round 32, N1301; round 34, N1512).
func inventoryChangeTime(fs.FileInfo) (int64, bool) { return 0, false }
