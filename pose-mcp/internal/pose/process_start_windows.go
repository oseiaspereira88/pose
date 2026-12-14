//go:build windows

package pose

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
)

// platformProcessStart is pid's creation time in 100ns units; gone when no
// process has the pid, or the one that had it exited.
func platformProcessStart(pid int) (string, bool, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return "", true, nil
	}
	if err != nil {
		return "", false, err
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return "", false, err
	}
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return "", false, err
	}
	if code != 259 { // STILL_ACTIVE
		return "", true, nil
	}
	return fmt.Sprintf("%d", created.Nanoseconds()/100), false, nil
}
