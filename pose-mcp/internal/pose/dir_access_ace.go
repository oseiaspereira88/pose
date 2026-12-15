package pose

// Windows access-control values, spelled here so the classification is
// tested on every platform (batch round 48, relocation Mask27).
const (
	aceTypeAccessAllowed = 0x0
	aceFlagInheritOnly   = 0x8

	fileAddFile         = 0x2
	fileAddSubdirectory = 0x4
	fileDeleteChild     = 0x40
	accessDelete        = 0x10000
	accessWriteDAC      = 0x40000
	accessWriteOwner    = 0x80000
	genericAll          = 0x10000000
	genericWrite        = 0x40000000
)

// dirWriteMask is the access that lets another account put, replace or
// remove what a directory holds, a directory as well as a file, or take the
// directory over.
const dirWriteMask = fileAddFile | fileAddSubdirectory | fileDeleteChild | accessDelete |
	accessWriteDAC | accessWriteOwner | genericAll | genericWrite

// aceGrantsDirWrite reports whether an access-control entry of a
// directory's DACL allows writing in that directory itself: an allowing
// entry, not only inherited by children, whose mask holds any write bit.
func aceGrantsDirWrite(aceType, aceFlags uint8, mask uint32) bool {
	return aceType == aceTypeAccessAllowed && aceFlags&aceFlagInheritOnly == 0 && mask&dirWriteMask != 0
}
