//go:build linux

package pose

// Leftover reviewer processes, the fallback of an embedder that does not run
// the adapter under the review run shim (review_shim.go), which is the Linux
// path of the pose command (spec
// pose-review-run-reaps-lingering-reviewer-processes R1, L6): an adapter such as
// `codex exec` runs each command in a session of its own, so killing the
// adapter's process group misses a command the reviewer left running, and
// that command keeps writing into the run's runtime directory while the
// cleanup inventory reads it. Every process of the run inherits
// SealedCheckoutEnv naming the run's checkout, so the dispatch finds them by
// that entry, ends them and waits for them before the inventory.
//
// Each process is pinned by a pidfd before it is signalled, and its
// environment is read again through the pinned process, so a pid reused by
// an unrelated process between the scan and the signal is never killed
// (review round 1, N3). A scan that cannot list or read the state of the
// processes fails. A process of this user whose environment cannot be read
// (one that made itself non-inspectable) cannot be matched: one that already
// existed before the adapter started is not the run's and is skipped; any
// other may be the run's, so the scan fails and the run stays unconcludable
// (review round 2, N2).

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// reapSealedCheckoutProcesses ends every process whose environment names
// worktree as its sealed checkout and returns a description of each. An
// error means the run's processes could not be proven ended within the bound.
func reapSealedCheckoutProcesses(worktree string, baseline map[int]string) ([]string, int, error) {
	if worktree == "" {
		return nil, 0, nil
	}
	entry := []byte(SealedCheckoutEnv + "=" + worktree)
	var reaped []string
	seen := map[int]bool{}
	deadline := time.Now().Add(reviewReapWait)
	unreadable := 0
	for {
		alive, opaque, err := reviewMarkedProcesses(entry, deadline)
		if err != nil {
			return reaped, unreadable, err
		}
		unreadable = 0
		for pid, start := range opaque {
			if prior, ok := baseline[pid]; !ok || prior != start {
				return reaped, unreadable, fmt.Errorf("process %d of this user started during the run and cannot be inspected; it may be the run's and was not ended", pid)
			}
			unreadable++
		}
		for _, pid := range alive {
			if !seen[pid] {
				seen[pid] = true
				// Only the pid: the name is the reviewer's to choose and is not
				// recorded (review round 7, N4).
				reaped = append(reaped, strconv.Itoa(pid))
			}
			if err := killPinnedMarkedProcess(pid, entry); err != nil {
				return reaped, unreadable, err
			}
		}
		if len(alive) == 0 {
			return reaped, unreadable, nil
		}
		if time.Now().After(deadline) {
			return reaped, unreadable, fmt.Errorf("%d process(es) of the run could not be ended", len(alive))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// reviewMarkedProcesses lists the live processes whose environment holds
// entry, and counts this user's processes whose environment could not be
// read. A process that is gone is skipped.
func reviewMarkedProcesses(entry []byte, deadline time.Time) ([]int, map[int]string, error) {
	dirs, err := os.ReadDir("/proc")
	if err != nil {
		return nil, nil, fmt.Errorf("the run's processes could not be listed: %w", err)
	}
	unreadable := map[int]string{}
	self, uid := os.Getpid(), os.Getuid()
	var out []int
	for _, d := range dirs {
		if !deadline.IsZero() && time.Now().After(deadline) {
			return nil, unreadable, fmt.Errorf("the run's processes could not be scanned within the bound")
		}
		pid, err := strconv.Atoi(d.Name())
		if err != nil || pid == self {
			continue
		}
		marked, err := reviewProcessMarked(pid, entry)
		switch {
		case reviewProcessGoneErr(err):
			continue
		case err != nil:
			if owner, oerr := reviewProcessOwner(pid); oerr == nil && owner != uid {
				continue // another user's process never inherits this run's environment
			} else if reviewProcessGoneErr(oerr) {
				continue
			}
			start, serr := processStartTime(pid)
			if reviewProcessGoneErr(serr) {
				continue
			}
			if serr != nil || start == "" {
				return nil, unreadable, fmt.Errorf("process %d start could not be read: %v", pid, serr)
			}
			unreadable[pid] = start
			continue
		case !marked:
			continue
		}
		zombie, err := reviewProcessZombie(pid)
		if reviewProcessGoneErr(err) || err == nil && zombie {
			continue
		}
		if err != nil {
			return nil, unreadable, fmt.Errorf("process %d state could not be read: %w", pid, err)
		}
		out = append(out, pid)
	}
	return out, unreadable, nil
}

// killPinnedMarkedProcess signals pid only through a pidfd opened on it,
// after the environment read through that same pinned process still holds
// entry.
func killPinnedMarkedProcess(pid int, entry []byte) error {
	fd, err := unix.PidfdOpen(pid, 0)
	if errors.Is(err, unix.ESRCH) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("process %d could not be pinned: %w", pid, err)
	}
	defer unix.Close(fd)
	// The pidfd names one process for its lifetime; if pid was reused before
	// it was opened, the new process does not carry this run's entry.
	marked, err := reviewProcessMarked(pid, entry)
	if reviewProcessGoneErr(err) || err == nil && !marked {
		return nil
	}
	if err != nil {
		return fmt.Errorf("process %d could not be inspected: %w", pid, err)
	}
	if err := unix.PidfdSendSignal(fd, unix.SIGKILL, nil, 0); err != nil && !errors.Is(err, unix.ESRCH) {
		return fmt.Errorf("process %d could not be ended: %w", pid, err)
	}
	return nil
}

// runtimeProcessesProvenEnded reports whether a complete scan finds no
// process that inherited dir as its TMPDIR or dir's worktree as its sealed
// checkout: every process a run starts inherits both.
//
// A process whose environment cannot be read is the run's only if it
// started after the run was marked, as the reap's baseline does: one older
// than the mark, such as the user's service manager, never is.
func runtimeProcessesProvenEnded(dir string) bool {
	mark, err := os.Lstat(filepath.Join(dir, TerminationUnconfirmedFile))
	if err != nil {
		return false
	}
	deadline := time.Now().Add(5 * time.Second)
	for _, entry := range [][]byte{[]byte("TMPDIR=" + dir), []byte(SealedCheckoutEnv + "=" + filepath.Join(dir, "worktree"))} {
		alive, opaque, err := reviewMarkedProcesses(entry, deadline)
		if err != nil || len(alive) > 0 {
			return false
		}
		for pid := range opaque {
			started, ok := processStartWall(pid)
			if !ok || !started.Before(mark.ModTime()) {
				return false
			}
		}
	}
	// The environment is only one tag: a helper started with a clean
	// environment can still hold the runtime as its directory, an open
	// file or an argument. No process of this user may reference dir, and
	// one that cannot be inspected is the run's unless it predates the
	// mark (batch round 37, reclaims S1).
	return !processesReferenceDir(dir, mark.ModTime(), deadline)
}

// processesReferenceDir reports whether a process of this user names dir
// in its command line or holds it, or a path under it, as its working
// directory, root or an open file; an error or a process that cannot be
// read and started after since counts as one.
func processesReferenceDir(dir string, since, deadline time.Time) bool {
	dirs, err := os.ReadDir("/proc")
	if err != nil {
		return true
	}
	self, uid := os.Getpid(), os.Getuid()
	under := func(target string) bool {
		return target == dir || strings.HasPrefix(target, dir+string(os.PathSeparator))
	}
	for _, d := range dirs {
		if time.Now().After(deadline) {
			return true
		}
		pid, err := strconv.Atoi(d.Name())
		if err != nil || pid == self {
			continue
		}
		if owner, oerr := reviewProcessOwner(pid); reviewProcessGoneErr(oerr) || oerr == nil && owner != uid {
			continue
		}
		base := filepath.Join("/proc", d.Name())
		opaque := false
		cmdline, err := os.ReadFile(filepath.Join(base, "cmdline"))
		switch {
		case reviewProcessGoneErr(err):
			continue
		case err != nil:
			opaque = true
		case strings.Contains(string(cmdline), dir):
			return true
		}
		for _, link := range []string{"cwd", "root"} {
			target, err := os.Readlink(filepath.Join(base, link))
			if err == nil && link == "cwd" && under(target) {
				return true
			}
			if err != nil && !reviewProcessGoneErr(err) {
				opaque = true
			}
		}
		fds, err := os.ReadDir(filepath.Join(base, "fd"))
		if err != nil && !reviewProcessGoneErr(err) {
			opaque = true
		}
		for _, fd := range fds {
			if target, err := os.Readlink(filepath.Join(base, "fd", fd.Name())); err == nil && under(target) {
				return true
			}
		}
		if opaque {
			started, ok := processStartWall(pid)
			if !ok || !started.Before(since) {
				return true
			}
		}
	}
	return false
}

// processStartWall is when pid started, from its start in clock ticks
// since boot and the boot time.
func processStartWall(pid int) (time.Time, bool) {
	ticks, err := processStartTime(pid)
	if err != nil {
		return time.Time{}, false
	}
	n, err := strconv.ParseInt(ticks, 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	raw, err := os.ReadFile("/proc/stat")
	if err != nil {
		return time.Time{}, false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if rest, ok := strings.CutPrefix(line, "btime "); ok {
			boot, err := strconv.ParseInt(strings.TrimSpace(rest), 10, 64)
			if err != nil {
				return time.Time{}, false
			}
			// USER_HZ is 100 on every Linux the engine supports.
			return time.Unix(boot, 0).Add(time.Duration(n) * 10 * time.Millisecond), true
		}
	}
	return time.Time{}, false
}

func reviewProcessMarked(pid int, entry []byte) (bool, error) {
	environ, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "environ"))
	if err != nil {
		return false, err
	}
	for _, kv := range bytes.Split(environ, []byte{0}) {
		if bytes.Equal(kv, entry) {
			return true, nil
		}
	}
	return false, nil
}

func reviewProcessOwner(pid int) (int, error) {
	info, err := os.Stat(filepath.Join("/proc", strconv.Itoa(pid)))
	if err != nil {
		return 0, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, fmt.Errorf("process %d owner unavailable", pid)
	}
	return int(st.Uid), nil
}

func reviewProcessGoneErr(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH)
}

func reviewProcessName(pid int) string {
	raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "comm"))
	if err != nil {
		return "?"
	}
	return strings.TrimSpace(string(raw))
}

func reviewProcessZombie(pid int) (bool, error) {
	raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return false, err
	}
	// The state follows the parenthesised command name.
	if i := bytes.LastIndexByte(raw, ')'); i >= 0 && i+2 < len(raw) {
		return raw[i+2] == 'Z', nil
	}
	return false, fmt.Errorf("process %d state is unreadable", pid)
}

// reviewOpaqueProcessBaseline records, before the adapter starts, the
// processes of this user whose environment cannot be read, by pid and start
// time: they cannot be the run's.
func reviewOpaqueProcessBaseline() map[int]string {
	_, opaque, _ := reviewMarkedProcesses([]byte(SealedCheckoutEnv+"=\x00"), time.Time{})
	return opaque
}
