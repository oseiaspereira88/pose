//go:build linux

package cli

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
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
	out, _ := processDescendantsScan(pid)
	return out
}

// processDescendantsScan is processDescendants and whether the scan read
// every process: one whose stat cannot be read while it still exists may be
// a descendant, and a scan missing it is incomplete (batch round 35, runs
// Scan10). A process that ended meanwhile is no gap.
// procStatRead reads a process's stat; tests stand in an unreadable one.
var procStatRead = procStat

func processDescendantsScan(pid int) ([]processHandle, bool) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, false
	}
	complete := true
	children := map[int][]processHandle{}
	for _, e := range entries {
		p, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		f := procStatRead(p)
		if f == nil {
			// Only a process proven gone is no gap: an Lstat that fails
			// for another reason than absence leaves it possibly live
			// (batch round 36, runs Scan11).
			if _, err := os.Lstat("/proc/" + e.Name()); !errors.Is(err, fs.ErrNotExist) {
				complete = false
			}
			continue
		}
		pp, err := strconv.Atoi(f[1])
		if err != nil {
			complete = false
			continue
		}
		children[pp] = append(children[pp], processHandle{pid: p, start: f[19]})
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
	return out, complete
}

// killOwnedProcess kills pid when it is still the life start names. The
// signal is bound to that life: a pidfd is opened first, the start time is
// checked after it, and the signal goes through the pidfd, so a pid reused
// in between is never signalled. No process group is signalled: membership
// can change between any check and a numeric group kill (batch round 30,
// Kill5; batch round 33, N3). Each descendant is signalled on its own.
func killOwnedProcess(pid int, start string, owned map[int]bool) {
	if start == "" || !owned[pid] {
		return
	}
	fd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return
	}
	defer unix.Close(fd)
	if f := procStat(pid); f == nil || f[19] != start {
		return
	}
	_ = unix.PidfdSendSignal(fd, unix.SIGKILL, nil, 0)
}

// waitExitedNoReap blocks until pid exits and leaves it unreaped: its PID
// and process group stay reserved until the caller reaps it (batch round
// 34, runs N5). False when the wait could not be made.
func waitExitedNoReap(pid int) bool {
	var info unix.Siginfo
	for {
		err := unix.Waitid(unix.P_PID, pid, &info, unix.WEXITED|unix.WNOWAIT, nil)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		return err == nil
	}
}
