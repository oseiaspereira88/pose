//go:build !unix

package pose

import "os"

// openRegularNoFollow opens path; where the platform has no no-follow or
// non-blocking open, the caller's check of the opened object still refuses a
// replacement.
func openRegularNoFollow(path string) (*os.File, error) {
	return os.Open(path)
}

// openNonBlockFlag is 0 where the platform has no non-blocking open.
const openNonBlockFlag = 0

// fileIdentity is "" where the platform gives no portable identity.
func fileIdentity(os.FileInfo) string { return "" }

// FileOwnedByCurrentUser cannot be checked portably here; access control is
// the platform's.
func FileOwnedByCurrentUser(os.FileInfo) bool { return true }

// openNoFollowFlag is 0 where the platform has no such flag; callers check
// the entry with Lstat before and after the open.
const openNoFollowFlag = 0
