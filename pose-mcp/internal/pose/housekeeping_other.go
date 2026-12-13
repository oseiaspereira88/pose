//go:build !unix

package pose

import (
	"io/fs"
	"os"
	"path/filepath"
)

// ownedByCurrentUser cannot read an owner here: an entry is the user's only
// in a temporary directory inside the user's own profile, the per-user
// default. A shared one, set by an override, leaves every entry uncertain,
// and uncertain entries are kept (batch round 32, N8).
// The check is made on resolved paths: a junction or link in the profile to
// shared storage leaves the lexical path inside it, and an entry whose
// location cannot be resolved is not the user's (batch round 33, N7).
func ownedByCurrentUser(path string, _ fs.FileInfo) bool {
	home, err := os.UserHomeDir()
	if err != nil || !insideUserProfile(filepath.Dir(path), home) {
		return false
	}
	return resolvedInsideProfile(path, home)
}
