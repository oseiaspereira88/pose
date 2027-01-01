//go:build windows

package delegation

import "os"

// StateDirOwner is not checked on Windows, where ownership and mode bits are
// not the access model; the link refusal still applies (spec
// pose-delegation-task-detach-and-state, Security).
func StateDirOwner(os.FileInfo) (user, root bool) { return true, false }

func stateDirWritableByOthers(os.FileInfo, bool) bool { return false }
