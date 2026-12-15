//go:build windows

package pose

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// DirWritableByOthers names an account other than the current user, SYSTEM,
// the Administrators group and CREATOR OWNER that the directory's DACL lets
// write in it, or "" for none. On Windows the publication trusts that no
// such account exists (spec pose-instance-relocation-journal, Accepted
// limit L2; batch round 47, relocation Win26), and pose doctor says when one
// does.
func DirWritableByOthers(path string) (string, error) {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return "", err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return "", err
	}
	if dacl == nil {
		return "Everyone (no DACL)", nil
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return "", err
	}
	trusted := []*windows.SID{user.User.Sid}
	for _, known := range []windows.WELL_KNOWN_SID_TYPE{windows.WinLocalSystemSid, windows.WinBuiltinAdministratorsSid, windows.WinCreatorOwnerSid} {
		sid, err := windows.CreateWellKnownSid(known)
		if err != nil {
			return "", err
		}
		trusted = append(trusted, sid)
	}
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return "", err
		}
		if ace == nil {
			return "", errors.New("an entry of the DACL cannot be read")
		}
		// Only an allowing entry that applies to the directory itself
		// grants anything here.
		if !aceGrantsDirWrite(ace.Header.AceType, ace.Header.AceFlags, uint32(ace.Mask)) {
			continue
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		known := false
		for _, t := range trusted {
			if sid.Equals(t) {
				known = true
				break
			}
		}
		if !known {
			return sid.String(), nil
		}
	}
	return "", nil
}
