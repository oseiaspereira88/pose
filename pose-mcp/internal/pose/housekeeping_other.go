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
func ownedByCurrentUser(path string, _ fs.FileInfo) bool {
	home, err := os.UserHomeDir()
	return err == nil && insideUserProfile(filepath.Dir(path), home)
}
