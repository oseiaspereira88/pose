//go:build unix

package cli

import (
	"fmt"
	"strings"

	"golang.org/x/sys/unix"
)

// openDirNoFollow opens rel below root one component at a time, never
// following a link, so a parent replaced by a link is refused rather than
// followed (batch round 34, knowledge Move4).
func openDirNoFollow(root, rel string) (int, error) {
	fd, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return -1, err
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			unix.Close(fd)
			return -1, fmt.Errorf("%s leaves the project", rel)
		}
		next, err := unix.Openat(fd, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		unix.Close(fd)
		if err != nil {
			return -1, fmt.Errorf("its directory %s is a link or cannot be opened: %w", rel, err)
		}
		fd = next
	}
	return fd, nil
}
