//go:build linux

package cli

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// bindChildLifetime makes a batch child stop when the batch command dies,
// even by SIGKILL: the child's own stop then ends its adapter (batch round
// 28, Round3Ownership).
func bindChildLifetime(cmd *exec.Cmd) {
	if cmd.SysProcAttr != nil {
		cmd.SysProcAttr.Pdeathsig = syscall.SIGTERM
	}
}

// procStat reads the fields after the command name of /proc/<pid>/stat:
// [0] state, [1] ppid, [2] pgrp, ..., [19] starttime.
func procStat(pid int) []string {
	f, _ := procStatErr(pid)
	return f
}

// procStatErr is procStat, and whether the process is known gone: only a
// stat file that does not exist says so (batch round 30, Registry5).
func procStatErr(pid int) ([]string, bool) {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return nil, errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH)
	}
	end := strings.LastIndex(string(raw), ")")
	if end < 0 {
		return nil, false
	}
	fields := strings.Fields(string(raw[end+1:]))
	if len(fields) < 20 {
		return nil, false
	}
	return fields, false
}

// processStartTime identifies one life of pid, so a reused pid is not taken
// for the recorded process.
func processStartTime(pid int) string {
	if f := procStat(pid); f != nil {
		return f[19]
	}
	return ""
}

// processAlive reports whether pid runs (a zombie has ended) and, when start
// is known, is the life recorded.
func processAlive(pid int, start string) bool {
	f, gone := procStatErr(pid)
	if f == nil {
		// Data that cannot be read is not death (batch round 30,
		// Registry5).
		return !gone
	}
	if f[0] == "Z" || f[0] == "X" {
		return false
	}
	return start == "" || f[19] == start
}

// processDescendants lists every process under pid, read before pid is
// killed: once it dies, its descendants are reparented and lost to the walk.
// Each is returned with the start time read in the same pass as its parent
// link, so a PID reused before the kill is never taken for the descendant
// (batch round 32, N3).
func processDescendants(pid int) []processHandle {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	children := map[int][]processHandle{}
	for _, e := range entries {
		p, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		if f := procStat(p); f != nil {
			if pp, err := strconv.Atoi(f[1]); err == nil {
				children[pp] = append(children[pp], processHandle{pid: p, start: f[19]})
			}
		}
	}
	out := []processHandle{}
	queue := []int{pid}
	seen := map[int]bool{pid: true}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		for _, c := range children[next] {
			if !seen[c.pid] {
				seen[c.pid] = true
				out = append(out, c)
				queue = append(queue, c.pid)
			}
		}
	}
	return out
}

// killOwnedProcess kills pid when it is still the life start names, and
// its process group only when every member of the group is owned (batch
// round 30, Kill5).
func killOwnedProcess(pid int, start string, owned map[int]bool) {
	f := procStat(pid)
	if f == nil || start == "" || f[19] != start {
		return
	}
	if g, err := strconv.Atoi(f[2]); err == nil && g > 1 && owned[g] && groupOwned(g, owned) {
		_ = syscall.Kill(-g, syscall.SIGKILL)
	}
	if again := procStat(pid); again != nil && again[19] == start {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}

// groupOwned reports whether every process in group g is owned; a /proc
// that cannot be listed owns nothing.
func groupOwned(g int, owned map[int]bool) bool {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return false
	}
	want := strconv.Itoa(g)
	for _, e := range entries {
		p, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		// A member whose record cannot be read is not known to be owned:
		// the group is not signalled (batch round 32, N3).
		f, gone := procStatErr(p)
		if f == nil {
			if !gone {
				return false
			}
			continue
		}
		if f[2] == want && !owned[p] {
			return false
		}
	}
	return true
}
