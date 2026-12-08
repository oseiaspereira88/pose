//go:build !unix

package pose

import "io/fs"

type inventoryID struct{}

// inventoryFileID: without a portable identity, the size, time and mode decide.
func inventoryFileID(fs.FileInfo) (inventoryID, bool) { return inventoryID{}, false }
