//go:build windows

package pose

import (
	"fmt"
	"os"
)

// identifyStartLockProcess records the start time of the current process,
// which, with the host, identifies it: a runtime's owner is judged by it
// (batch round 38, reclaims W9). A start lock is still judged only on
// Linux.
func identifyStartLockProcess(owner *StartLockOwner) {
	owner.ProcessStart, _, _ = platformProcessStart(owner.PID)
}

// probeStartLockOwner cannot prove a start lock's owner dead without the
// boot and machine identity Linux exposes, so a lock held by another call
// is always owner-unknown here and is removed only by a person (R7 declares
// the platform limit).
func probeStartLockOwner(owner StartLockOwner) (string, string) {
	return LockOwnerUnknown, "the liveness of a lock owner can be checked only on Linux; confirm no start is running before removing the lock"
}

// probeRuntimeOwner judges the owner a run's runtime published, whose
// runtime lock was just found free: on this host, a pid that is not
// running, or runs a process started at another time, is not the owner
// (batch round 38, reclaims W9).
func probeRuntimeOwner(owner StartLockOwner) (string, string) {
	host, _ := os.Hostname()
	if owner.Host == "" || owner.Host != host || owner.PID <= 0 || owner.ProcessStart == "" {
		return LockOwnerUnknown, fmt.Sprintf("held by pid %d on %s, whose start was not recorded here; its liveness cannot be checked", owner.PID, owner.Host)
	}
	started, gone, err := platformProcessStart(owner.PID)
	switch {
	case gone:
		return LockOwnerDead, fmt.Sprintf("pid %d is not running", owner.PID)
	case err != nil:
		return LockOwnerUnknown, fmt.Sprintf("pid %d cannot be inspected: %v", owner.PID, err)
	case started != owner.ProcessStart:
		return LockOwnerDead, fmt.Sprintf("pid %d now belongs to another process", owner.PID)
	}
	return LockOwnerActive, fmt.Sprintf("held by running pid %d (%s, since %s)", owner.PID, owner.Operation, owner.AcquiredAt)
}
