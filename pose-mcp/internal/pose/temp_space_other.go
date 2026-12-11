//go:build !(linux || darwin)

package pose

// FreeBytes cannot read the free space on this platform.
func FreeBytes(dir string) (uint64, bool) { return 0, false }
