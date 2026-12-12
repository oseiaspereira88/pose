//go:build !unix

package pose

import "io/fs"

// ownedByCurrentUser: TMPDIR is per user on these platforms.
func ownedByCurrentUser(fs.FileInfo) bool { return true }
