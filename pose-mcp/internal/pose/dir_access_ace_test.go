package pose

import "testing"

// TestAnEntryThatLetsAnotherAccountWriteIsSeen covers batch round 48,
// relocation Mask27: an entry granting only FILE_ADD_SUBDIRECTORY lets an
// account put a directory where the publication stages, and counts; a deny
// entry, an inherit-only one, and read access do not.
func TestAnEntryThatLetsAnotherAccountWriteIsSeen(t *testing.T) {
	for _, c := range []struct {
		name         string
		typ, flags   uint8
		mask         uint32
		grantsAccess bool
	}{
		{"add subdirectory only", aceTypeAccessAllowed, 0, fileAddSubdirectory, true},
		{"add file", aceTypeAccessAllowed, 0, fileAddFile, true},
		{"delete child", aceTypeAccessAllowed, 0, fileDeleteChild, true},
		{"generic write", aceTypeAccessAllowed, 0, genericWrite, true},
		{"generic all", aceTypeAccessAllowed, 0, genericAll, true},
		{"write DAC", aceTypeAccessAllowed, 0, accessWriteDAC, true},
		{"read and list", aceTypeAccessAllowed, 0, 0x1 | 0x20 | 0x80, false},
		{"inherit only", aceTypeAccessAllowed, aceFlagInheritOnly, genericAll, false},
		{"deny", 0x1, 0, genericAll, false},
	} {
		if got := aceGrantsDirWrite(c.typ, c.flags, c.mask); got != c.grantsAccess {
			t.Errorf("Mask27: %s: %v, want %v", c.name, got, c.grantsAccess)
		}
	}
}
