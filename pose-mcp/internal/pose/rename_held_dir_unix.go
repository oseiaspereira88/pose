//go:build unix

package pose

import (
	"os"

	"golang.org/x/sys/unix"
)

// renameFromHeldDir renames name in the held directory src to base in dst,
// through their open descriptors: a directory put at src's name meanwhile
// is never the source (batch round 45, relocation Swap24).
func renameFromHeldDir(src *os.Root, name string, dst *os.Root, base string) error {
	from, err := src.Open(".")
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := dst.Open(".")
	if err != nil {
		return err
	}
	defer to.Close()
	if err := unix.Renameat(int(from.Fd()), name, int(to.Fd()), base); err != nil {
		return &os.LinkError{Op: "renameat", Old: name, New: base, Err: err}
	}
	return nil
}
