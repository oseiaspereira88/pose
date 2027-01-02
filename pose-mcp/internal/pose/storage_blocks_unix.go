//go:build unix

package pose

import (
	"os"
	"syscall"
)

func storageBlocks(info os.FileInfo) (int64, bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return int64(st.Blocks) * 512, true
}

// releasedBlocks is what removing this name frees: nothing while another name
// holds the same file.
func releasedBlocks(info os.FileInfo) (int64, bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	if st.Nlink > 1 {
		return 0, true
	}
	return int64(st.Blocks) * 512, true
}
