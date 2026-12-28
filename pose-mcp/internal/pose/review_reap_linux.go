//go:build linux

package pose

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
)

// Without the shim, a process that has left the group may already be
// reparented. A matching checkout is evidence of possible residual work,
// never proof of ownership. Keep cleanup incomplete and do not signal it.
func reapSealedCheckoutProcesses(worktree string, baseline map[int]string) ([]string, int, error) {
	if worktree == "" {
		return nil, 0, nil
	}
	return verifyCheckoutProcesses([]byte(SealedCheckoutEnv+"="+worktree), baseline, reviewMarkedProcesses)
}

// During exec a concurrent process can briefly deny access to environ.
// Recheck the entire inventory under the original deadline. Never accept a
// partial scan or retry a positive match, even when its PID later disappears.
func verifyCheckoutProcesses(entry []byte, baseline map[int]string, scan func([]byte, time.Time) ([]int, map[int]string, error)) ([]string, int, error) {
	return verifyCheckoutWithin(entry, baseline, scan, engineEffects().Now, time.Sleep)
}

// Delays are bounded, but the original deadline is the sole retry budget.
// Always repeat a full scan. An unreadable PID can exit during a retry and
// another process may have inherited the marker in the meantime.
func verifyCheckoutWithin(entry []byte, baseline map[int]string, scan func([]byte, time.Time) ([]int, map[int]string, error), now func() time.Time, sleep func(time.Duration)) ([]string, int, error) {
	deadline := now().Add(reviewReapWait)
	var lastOpaque int
	incomplete := func(cause error) error {
		if lastOpaque == 0 {
			return cause
		}
		return fmt.Errorf("process %d of this user started during the run and could not be inspected; termination unconfirmed: %w", lastOpaque, cause)
	}
	for attempt := 0; ; attempt++ {
		alive, opaque, err := scan(entry, deadline)
		if err != nil {
			return nil, 0, incomplete(err)
		}
		if len(alive) > 0 {
			return nil, len(opaque), fmt.Errorf("cannot prove ownership of process %d matching the sealed checkout", alive[0])
		}
		unknown := 0
		for pid, start := range opaque {
			if prior, ok := baseline[pid]; !ok || prior != start {
				unknown = pid
				break
			}
		}
		if unknown != 0 {
			lastOpaque = unknown
		}
		if !now().Before(deadline) {
			return nil, 0, incomplete(fmt.Errorf("the run's processes could not be scanned within the bound"))
		}
		if unknown == 0 {
			return nil, len(opaque), nil
		}
		delay := time.Duration(min(attempt+1, 10)) * 10 * time.Millisecond
		if deadline.Sub(now()) <= delay {
			return nil, 0, fmt.Errorf("process %d of this user started during the run and cannot be inspected; it may be the run's and was not ended", unknown)
		}
		sleep(delay)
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
		if !deadline.IsZero() && engineEffects().Now().After(deadline) {
			return nil, unreadable, fmt.Errorf("the run's processes could not be scanned within the bound")
		}
		pid, err := strconv.Atoi(d.Name())
		if err != nil || pid == self {
			continue
		}
		// Already exited processes cannot retain work. Avoid opening their
		// environments or re-reading ownership and start time on busy hosts
		// with many unreaped children. An inconclusive stat still needs a scan.
		if zombie, zerr := reviewProcessZombie(pid); reviewProcessGoneErr(zerr) || zerr == nil && zombie {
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
			// A non-dumpable process can leave an unreadable zombie.
			// It has exited even if its parent has not yet called Wait.
			if zombie, zerr := reviewProcessZombie(pid); reviewProcessGoneErr(zerr) || zerr == nil && zombie {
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
