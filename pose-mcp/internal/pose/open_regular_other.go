//go:build !unix

package pose

import "os"

// openRegularNoFollow opens path; where the platform has no no-follow or
// non-blocking open, the caller's check of the opened object still refuses a
// replacement.
func openRegularNoFollow(path string) (*os.File, error) {
	return os.Open(path)
}
