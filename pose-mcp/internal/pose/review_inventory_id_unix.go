//go:build unix

package pose

import (
	"io/fs"
	"syscall"
)

type inventoryID struct{ dev, ino uint64 }

// inventoryFileID is the device and inode of info's stat, whether os or an
// operation's read view produced it.
func inventoryFileID(info fs.FileInfo) (inventoryID, bool) {
	switch st := info.Sys().(type) {
	case *syscall.Stat_t:
		if st != nil {
			return inventoryID{uint64(st.Dev), uint64(st.Ino)}, true
		}
	case syscall.Stat_t:
		return inventoryID{uint64(st.Dev), uint64(st.Ino)}, true
	}
	return inventoryID{}, false
}
