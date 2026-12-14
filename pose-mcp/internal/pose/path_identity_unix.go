//go:build unix

package pose

import "os"

// pathIdentity is the identity of the object at path itself, a link not
// followed, or "" when it cannot be read.
func pathIdentity(path string) string {
	info, err := os.Lstat(path)
	if err != nil {
		return ""
	}
	return fileIdentity(info)
}
