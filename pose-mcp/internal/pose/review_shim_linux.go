//go:build linux

package pose

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// RunReviewShim runs args (the adapter's path, then its argv) as the shim's
// only child, waits for it or for SIGTERM, ends every process left in the
// shim's subtree and returns the adapter's exit status.
func RunReviewShim(args []string) int {
	report := reviewShimReport{}
	var reportFile *os.File
	parent := 0
	if value := os.Getenv(ReviewShimReportEnv); value != "" {
		parent, _ = strconv.Atoi(value)
		// The report pipe is the shim's alone: the adapter never inherits it.
		syscall.CloseOnExec(3)
		reportFile = os.NewFile(3, "pose-review-shim-report")
	}
	_ = os.Unsetenv(ReviewShimReportEnv)
	cleanupDir := os.Getenv(ReviewShimCleanupDirEnv)
	_ = os.Unsetenv(ReviewShimCleanupDirEnv)
	write := func() {
		if reportFile == nil {
			return
		}
		raw := boundedReviewShimReport(report)
		_, _ = reportFile.Write(raw)
		_ = reportFile.Close()
	}
	if len(args) < 2 {
		report.Error = "the review shim was given no adapter"
		write()
		return 125
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM)
	// The dispatcher's death stops the shim the same way as a timeout.
	if err := unix.Prctl(unix.PR_SET_PDEATHSIG, uintptr(syscall.SIGTERM), 0, 0, 0); err != nil {
		report.Error = "the shim could not follow its dispatcher: " + err.Error()
		write()
		return 125
	}
	if parent != 0 && os.Getppid() != parent {
		report.Error = "the dispatcher ended before the shim started"
		write()
		return 125
	}
	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		report.Error = "the shim could not become the subreaper of the run: " + err.Error()
		write()
		return 125
	}
	// No review work starts before the dispatcher registered this run with
	// its batch: a closed gate means it could not, and nothing runs (batch
	// round 33, runs N1).
	if os.Getenv(ReviewShimGateEnv) != "" {
		_ = os.Unsetenv(ReviewShimGateEnv)
		syscall.CloseOnExec(4)
		gate := os.NewFile(4, "pose-review-shim-gate")
		var b [1]byte
		n, _ := gate.Read(b[:])
		_ = gate.Close()
		if n != 1 || b[0] != 1 {
			report.Error = "the dispatcher could not register the run with its batch; the adapter was not started"
			write()
			return 125
		}
	}
	cmd := &exec.Cmd{Path: args[0], Args: args[1:], Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Env: os.Environ()}
	if err := engineEffects().Start(cmd); err != nil {
		report.Error = "the adapter could not run: " + err.Error()
		// No adapter started: once its subtree is verified empty the run
		// is confirmed ended, so the failure is reported and its slot is
		// free for a retry (batch round 37, runs Start12).
		if _, rerr := reapShimSubtree(); rerr == nil {
			writeShimCleaned(cleanupDir)
		}
		write()
		return 127
	}
	done := make(chan error, 1)
	go func() { done <- engineEffects().Wait(cmd) }()
	code, stopped := 0, false
	var signaled syscall.Signal
	select {
	case err := <-done:
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
				signaled, code = status.Signal(), 128+int(status.Signal())
			} else {
				code = exit.ExitCode()
			}
		} else if err != nil {
			report.Error = "the adapter's end could not be read: " + err.Error()
		}
	case <-stop:
		stopped, code = true, 128+int(syscall.SIGTERM)
	}
	ended, err := reapShimSubtree()
	report.Ended = ended
	if err != nil && report.Error == "" {
		report.Error = err.Error()
	}
	if err == nil {
		writeShimCleaned(cleanupDir)
	}
	write()
	if stopped {
		return code
	}
	// An adapter ended by a signal is reported as ended by it: the shim ends
	// itself the same way, so the dispatcher reads what it would have read
	// without the shim.
	if signaled != 0 {
		signal.Reset(signaled)
		_ = syscall.Kill(os.Getpid(), signaled)
		time.Sleep(time.Second)
	}
	return code
}

// stopReviewShim asks a running shim to end its subtree and exit.
func stopReviewShim(cmd *exec.Cmd) func() error {
	return func() error { return cmd.Process.Signal(syscall.SIGTERM) }
}

// reapShimSubtree ends and reaps every child of the shim, including the
// orphans its subreaper status adopted, until none is left.
func reapShimSubtree() ([]string, error) {
	self := os.Getpid()
	var ended []string
	seen := map[int]bool{}
	deadline := engineEffects().Now().Add(reviewReapWait)
	// A process that cannot be inspected or ended is not a reason to stop:
	// the others are still ended, and the problem is reported at the end
	// (review round 9, N3).
	var problems []string
	note := func(err error) {
		if len(problems) < 8 {
			problems = append(problems, err.Error())
		}
	}
	for {
		children := 0
		problems = problems[:0]
		// /proc is read in batches under the deadline, never materialized
		// whole (review round 13, N3).
		dirs, err := readProcBatched(deadline)
		if err != nil {
			note(err)
		}
		for _, d := range dirs {
			// The bound holds per process, not only per listing (review round
			// 14, N4).
			if engineEffects().Now().After(deadline) {
				children++
				note(fmt.Errorf("the run's processes could not be scanned within the bound"))
				break
			}
			pid, err := strconv.Atoi(d.Name())
			if err != nil || pid == self {
				continue
			}
			st, err := readShimProcStat(pid)
			if reviewProcessGoneErr(err) {
				continue
			}
			if err != nil {
				// A process of another user is never the run's: with procfs
				// mounted hidepid it is visible and unreadable (review round 10,
				// N1). Only one of this user is an unknown that may be the run's.
				if owner, oerr := reviewProcessOwner(pid); reviewProcessGoneErr(oerr) || oerr == nil && owner != os.Getuid() {
					continue
				}
				children++
				note(fmt.Errorf("process %d could not be inspected: %w", pid, err))
				continue
			}
			if st.ppid != self {
				continue
			}
			children++
			if !st.zombie {
				// A pid is reported ended only once its signal was delivered
				// (review round 10, N3).
				if delivered, err := killPinnedChild(pid, self); err != nil {
					note(err)
				} else if delivered {
					seen[pid] = true
				}
			}
		}
		for {
			pid, err := unix.Wait4(-1, nil, unix.WNOHANG, nil)
			if pid <= 0 || err != nil {
				break
			}
			// A pid is reported ended once it was signalled and reaped
			// (review round 12, N2).
			if seen[pid] {
				delete(seen, pid)
				ended = append(ended, strconv.Itoa(pid))
			}
		}
		if children == 0 && len(problems) == 0 {
			return ended, nil
		}
		if engineEffects().Now().After(deadline) {
			return ended, fmt.Errorf("%d process(es) of the run could not be ended: %s", children, strings.Join(problems, "; "))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

type shimProcStat struct {
	ppid   int
	zombie bool
}

func readShimProcStat(pid int) (shimProcStat, error) {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return shimProcStat{}, err
	}
	text := string(raw)
	end := strings.LastIndexByte(text, ')')
	if end < 0 {
		return shimProcStat{}, fmt.Errorf("process %d stat is unreadable", pid)
	}
	f := strings.Fields(text[end+1:])
	if len(f) < 2 {
		return shimProcStat{}, fmt.Errorf("process %d stat is unreadable", pid)
	}
	ppid, err := strconv.Atoi(f[1])
	if err != nil {
		return shimProcStat{}, fmt.Errorf("process %d stat is unreadable", pid)
	}
	return shimProcStat{ppid: ppid, zombie: f[0] == "Z"}, nil
}

// killPinnedChild signals pid through a pidfd while it is still a child of
// parent: a pid reused by an unrelated process is never signalled. It says
// whether the signal reached the process; one that already ended was not
// ended by the shim and is not reported (review round 11, N2).
func killPinnedChild(pid, parent int) (bool, error) {
	fd, err := unix.PidfdOpen(pid, 0)
	if errors.Is(err, unix.ESRCH) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("process %d could not be pinned: %w", pid, err)
	}
	defer unix.Close(fd)
	st, err := readShimProcStat(pid)
	if reviewProcessGoneErr(err) || err == nil && (st.ppid != parent || st.zombie) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("process %d could not be inspected: %w", pid, err)
	}
	if err := unix.PidfdSendSignal(fd, unix.SIGKILL, nil, 0); err != nil {
		if errors.Is(err, unix.ESRCH) {
			return false, nil
		}
		return false, fmt.Errorf("process %d could not be ended: %w", pid, err)
	}
	return true, nil
}

// parseReviewShimReport reads the report the shim wrote to its pipe.
func parseReviewShimReport(raw []byte) (reviewShimReport, error) {
	var r reviewShimReport
	if len(raw) == 0 {
		return r, fmt.Errorf("the review shim left no report")
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return r, fmt.Errorf("the review shim report is unreadable: %w", err)
	}
	return r, nil
}

// readProcBatched lists the numeric entries of /proc in batches, and stops
// with an error once deadline passes.
func readProcBatched(deadline time.Time) ([]os.DirEntry, error) {
	f, err := os.Open("/proc")
	if err != nil {
		return nil, fmt.Errorf("the run's processes could not be listed: %w", err)
	}
	defer f.Close()
	var out []os.DirEntry
	for {
		batch, err := f.ReadDir(512)
		for _, d := range batch {
			if d.Name()[0] >= '0' && d.Name()[0] <= '9' {
				out = append(out, d)
			}
		}
		if err != nil || len(batch) == 0 {
			return out, nil
		}
		if engineEffects().Now().After(deadline) {
			return out, fmt.Errorf("the run's processes could not be listed within the bound")
		}
	}
}
