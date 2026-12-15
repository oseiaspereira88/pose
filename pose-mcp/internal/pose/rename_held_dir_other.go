//go:build !unix

package pose

import "os"

// renameFromHeldDir renames name in src to base in dst. Without renameat
// it goes through the parent, by the staging directory's name, which the
// open handle of src keeps from being replaced where the system refuses to
// rename an open directory.
func renameFromHeldDir(src *os.Root, name string, dst *os.Root, base string) error {
	return dst.Rename(name+"/"+name, base)
}
