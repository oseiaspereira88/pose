//go:build !unix && !windows

package pose

import (
	"os"
	"path/filepath"
)

func installProof(src *os.Root, name string, dst *os.Root, base string) error {
	rel, err := filepath.Rel(dst.Name(), filepath.Join(src.Name(), name))
	if err != nil {
		return err
	}
	if err := dst.Link(rel, base); err != nil {
		return err
	}
	_ = src.Remove(name)
	return nil
}
