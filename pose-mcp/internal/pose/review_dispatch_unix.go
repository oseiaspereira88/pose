//go:build !windows

package pose

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// isolateProcessGroup starts the adapter in its own process group, and makes
// the context's cancellation kill that whole group.
func isolateProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	bindAdapterLifetime(cmd.SysProcAttr)
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// killProcessGroup ends whatever the adapter left running.
func killProcessGroup(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	if err != nil {
		return err
	}
	return verifyReviewProcessGroup(cmd.Process.Pid)
}
func openReviewAdapterFile(path string) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}
func reviewSetupCommand(ctx context.Context, source *exec.Cmd) *exec.Cmd {
	cmd := exec.CommandContext(ctx, source.Path, source.Args[1:]...)
	cmd.Env = source.Env
	isolateProcessGroup(cmd)
	cmd.WaitDelay = time.Second
	return cmd
}

// Verify the covered Linux group after SIGKILL. Zombies have terminated and
// cannot hold pipes. Other Unix systems must prove the group has disappeared.
func verifyReviewProcessGroup(pid int) error {
	if runtime.GOOS != "linux" {
		if pid == -1 { // inventory capability probe, never a signal target
			return nil
		}
		return waitReviewGroupEmpty(pid, time.Second, syscall.Kill)
	}
	deadline := time.Now().Add(time.Second)
	for {
		entries, err := os.ReadDir("/proc")
		if err != nil {
			return fmt.Errorf("process-group termination could not be observed")
		}
		if len(entries) > 100000 {
			return fmt.Errorf("process inventory exceeds coverage")
		}
		alive := false
		for _, entry := range entries {
			if _, err := strconv.Atoi(entry.Name()); err != nil {
				continue
			}
			raw, err := os.ReadFile("/proc/" + entry.Name() + "/stat")
			if processGone(err) {
				continue
			}
			if err != nil {
				return fmt.Errorf("process inventory incomplete")
			}
			end := strings.LastIndex(string(raw), ")")
			if end < 0 {
				return fmt.Errorf("process inventory malformed")
			}
			fields := strings.Fields(string(raw[end+1:]))
			if len(fields) < 3 {
				return fmt.Errorf("process inventory malformed")
			}
			group, err := strconv.Atoi(fields[2])
			if err != nil {
				return fmt.Errorf("process group malformed")
			}
			if group == pid && fields[0] != "Z" && fields[0] != "X" {
				alive = true
				break
			}
		}
		if !alive {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("process group remained alive after termination")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// processGone reports the two ways a process exiting during the walk answers:
// the open finds no entry, or the read of an open entry finds no process.
func processGone(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ESRCH)
}

// processGroupProbe keeps when the process inventory was last observed in
// full. The probe asks whether this system lets the engine observe a process
// group's termination; that does not change between two verifications of a
// closeout, and the walk reads every /proc/<pid>/stat. A success holds for
// processGroupProbeTTL; a failure is never kept (spec
// pose-review-guard-reads-the-integrity-graph-in-place).
var processGroupProbe struct {
	sync.Mutex
	ok time.Time
}

const processGroupProbeTTL = time.Minute

// processGroupVerify is the walk the probe runs; tests count it.
var processGroupVerify = verifyReviewProcessGroup

func reviewProcessGroupAvailable() error {
	processGroupProbe.Lock()
	defer processGroupProbe.Unlock()
	if !processGroupProbe.ok.IsZero() && time.Since(processGroupProbe.ok) < processGroupProbeTTL {
		return nil
	}
	if err := processGroupVerify(-1); err != nil {
		return err
	}
	processGroupProbe.ok = time.Now()
	return nil
}
func openReviewRootFile(root *os.Root, path string) (*os.File, error) {
	return root.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}

// Signal zero checks existence without delivering a signal. Only ESRCH
// proves absence, even if this process cannot inspect the group's members.
func waitReviewGroupEmpty(id int, limit time.Duration, probe func(int, syscall.Signal) error) error {
	if id <= 1 {
		return fmt.Errorf("invalid review process group %d", id)
	}
	deadline := time.Now().Add(limit)
	for {
		err := probe(-id, 0)
		if errors.Is(err, syscall.ESRCH) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("cannot verify review process group: %w", err)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("process group remained alive after termination")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
