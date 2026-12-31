//go:build unix

package pose

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// installProof never emulates no-replace with a stat followed by rename.
// Both names are relative to the directories held by the publisher.
func installProof(src *os.Root, name string, dst *os.Root, base string) error {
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
	a, b := int(from.Fd()), int(to.Fd())
	err = moveProof(a, name, b, base)
	if errors.Is(err, unix.EINVAL) || linkUnsupported(err) {
		err = unix.Linkat(a, name, b, base, 0)
		if err == nil {
			_ = src.Remove(name)
		}
	}
	if err != nil {
		return &os.LinkError{Op: "install", Old: name, New: base, Err: err}
	}
	return nil
}
