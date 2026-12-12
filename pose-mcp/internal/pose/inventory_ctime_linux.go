//go:build linux

package pose

import (
	"io/fs"
	"syscall"
)

// inventoryChangeTime is the status-change time of info, which every write
// updates and no caller can set back.
func inventoryChangeTime(info fs.FileInfo) (int64, bool) {
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st != nil {
		return st.Ctim.Sec*1e9 + st.Ctim.Nsec, true
	}
	return 0, false
}
