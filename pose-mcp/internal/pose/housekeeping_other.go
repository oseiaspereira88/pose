//go:build !unix && !windows

package pose

import "io/fs"

// ownedByCurrentUser cannot read an owner here: every entry is uncertain,
// and uncertain entries are kept.
func ownedByCurrentUser(string, fs.FileInfo) bool { return false }
