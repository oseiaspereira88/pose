//go:build windows

package pose

import (
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// ownedByCurrentUser reads the entry's owner from its security descriptor
// and compares it with this process's user: a writable shared folder inside
// the profile can hold another account's entries, so a location is no proof
// (batch round 34, reclaims C10). The entry must also lie in a temporary
// directory inside the user's own profile, resolved, as before (batch
// rounds 32 and 33, N8 and N7). An owner that cannot be read leaves the
// entry uncertain, and uncertain entries are kept.
func ownedByCurrentUser(path string, _ fs.FileInfo) bool {
	home, err := os.UserHomeDir()
	if err != nil || !insideUserProfile(filepath.Dir(path), home) || !resolvedInsideProfile(path, home) {
		return false
	}
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil {
		return false
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return false
	}
	return windows.EqualSid(owner, user.User.Sid)
}
