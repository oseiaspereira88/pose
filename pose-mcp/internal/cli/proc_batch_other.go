//go:build !linux

package cli

import "os/exec"

// Outside Linux the batch cannot bind a child's lifetime nor walk the
// process tree: it stops the child's group only, as before, and a recorded
// child counts as ended (the guardrails ADR documents the limitation).
func bindChildLifetime(cmd *exec.Cmd)            {}
func processStartTime(pid int) string            { return "" }
func processAlive(pid int, start string) bool    { return false }
func processDescendants(pid int) []processHandle { return nil }

// processDescendantsScan cannot read descendants here: the scan is never
// complete.
func processDescendantsScan(pid int) ([]processHandle, bool)     { return nil, false }
func killProcessAndGroup(pid int)                                {}
func killOwnedProcess(pid int, start string, owned map[int]bool) {}

// waitExitedNoReap is unavailable here: the child is reaped by its wait.
func waitExitedNoReap(pid int) bool { return false }
