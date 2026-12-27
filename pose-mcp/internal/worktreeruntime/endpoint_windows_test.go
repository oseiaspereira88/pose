package worktreeruntime

import (
	"golang.org/x/sys/windows"
	"testing"
	"unsafe"
)

func TestWindowsPipeHasOnlyOwnerAccess(t *testing.T) {
	owner, err := ownerSID()
	if err != nil {
		t.Fatal(err)
	}
	l := pipeListener{owner: owner, path: pipeName(owner, t.TempDir())}
	h, err := l.instance(true)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	sid, _, err := sd.Owner()
	if err != nil || sid == nil || sid.String() != owner {
		t.Fatalf("owner: %v %v", sid, err)
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil || acl.AceCount != 1 {
		t.Fatalf("unexpected ACL: %v %v", acl, err)
	}
	var ace *windows.ACCESS_ALLOWED_ACE
	if err := windows.GetAce(acl, 0, &ace); err != nil {
		t.Fatal(err)
	}
	if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || (*windows.SID)(unsafe.Pointer(&ace.SidStart)).String() != owner {
		t.Fatal("unexpected ACE")
	}
	if second, e := l.instance(true); e == nil {
		windows.CloseHandle(second)
		t.Fatal("a second first instance claimed the pipe")
	}
}
