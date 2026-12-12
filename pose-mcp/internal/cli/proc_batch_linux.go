//go:build linux

package cli

import (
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
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return nil
	}
	end := strings.LastIndex(string(raw), ")")
	if end < 0 {
		return nil
	}
	fields := strings.Fields(string(raw[end+1:]))
	if len(fields) < 20 {
		return nil
	}
	return fields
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
	f := procStat(pid)
	if f == nil || f[0] == "Z" || f[0] == "X" {
		return false
	}
	return start == "" || f[19] == start
}

// processDescendants lists every process under pid, read before pid is
// killed: once it dies, its descendants are reparented and lost to the walk.
func processDescendants(pid int) []int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	children := map[int][]int{}
	for _, e := range entries {
		p, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		if f := procStat(p); f != nil {
			if pp, err := strconv.Atoi(f[1]); err == nil {
				children[pp] = append(children[pp], p)
			}
		}
	}
	out := []int{}
	queue := []int{pid}
	seen := map[int]bool{pid: true}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		for _, c := range children[next] {
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
				queue = append(queue, c)
			}
		}
	}
	return out
}

// killProcessAndGroup kills pid and the process group it leads or belongs to.
func killProcessAndGroup(pid int) {
	if f := procStat(pid); f != nil {
		if g, err := strconv.Atoi(f[2]); err == nil && g > 1 {
			_ = syscall.Kill(-g, syscall.SIGKILL)
		}
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
}
