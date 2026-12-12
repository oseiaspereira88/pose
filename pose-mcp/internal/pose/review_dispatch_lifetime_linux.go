//go:build linux

package pose

import "syscall"

// bindAdapterLifetime makes the adapter stop when the dispatch that started
// it dies, even by SIGKILL: no review adapter outlives its dispatcher (batch
// round 28, Round3Ownership).
func bindAdapterLifetime(attr *syscall.SysProcAttr) { attr.Pdeathsig = syscall.SIGTERM }
