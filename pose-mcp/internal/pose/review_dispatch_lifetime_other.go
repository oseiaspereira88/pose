//go:build !linux && !windows

package pose

import "syscall"

// bindAdapterLifetime has no parent-death signal outside Linux.
func bindAdapterLifetime(attr *syscall.SysProcAttr) {}
