package pose

import (
	"os"

	"golang.org/x/sys/windows"
)

// ExclusiveResidueFile requires a single name and the process owner's SID.
func ExclusiveResidueFile(f *os.File) bool {
	conn, err := f.SyscallConn()
	if err != nil {
		return false
	}
	var owned bool
	err = conn.Control(func(fd uintptr) {
		h := windows.Handle(fd)
		var info windows.ByHandleFileInformation
		if windows.GetFileInformationByHandle(h, &info) != nil || info.NumberOfLinks != 1 ||
			info.FileAttributes&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 {
			return
		}
		sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
		if err != nil {
			return
		}
		owner, _, err := sd.Owner()
		if err != nil || owner == nil {
			return
		}
		user, err := windows.GetCurrentProcessToken().GetTokenUser()
		owned = err == nil && windows.EqualSid(owner, user.User.Sid)
	})
	return err == nil && owned
}
