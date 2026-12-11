package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// groupStep is what preparing a group decided.
type groupStep int

const (
	groupStepSkip groupStep = iota
	groupStepHold
	groupStepHalt
	groupStepDispatch
)

// batchGroupJob is one group's dispatch in a parallel pass.
type batchGroupJob struct {
	group       int
	pending     []string
	args        []string
	started     bool
	code        int
	out, errOut string
}

// reviewBatchParallel is the --parallel of the running batch; 0 takes the
// setting.
var reviewBatchParallel int

// batchChildExecutable is the pose command a parallel dispatch runs: each
// group's dispatch is its own process, since a dispatch in this process
// changes its working directory.
var batchChildExecutable = os.Executable

// batchDispatchChild runs one group's dispatch; tests observe the schedule
// through it.
var batchDispatchChild = batchChildStep

// batchParallelism resolves how many groups this run dispatches at once:
// review.batch_parallel_groups, which --parallel may lower but never raise
// (spec pose-review-batch-runs-groups-in-parallel R1, D2).
func batchParallelism(root string, groups int) (int, error) {
	n, _, err := batchParallelismOf(root, groups)
	return n, err
}

// batchParallelismOf is batchParallelism with the problem of an unreadable
// or invalid setting, which falls back to one group (batch round 26, F07).
func batchParallelismOf(root string, groups int) (int, string, error) {
	ceiling, problem := posemodel.ReviewBatchParallelGroups(root, groups)
	n, err := batchParallelismWithin(ceiling)
	return n, problem, err
}

func batchParallelismWithin(ceiling int) (int, error) {
	if reviewBatchParallel == 0 {
		return ceiling, nil
	}
	if reviewBatchParallel > ceiling {
		return 0, fmt.Errorf("--parallel %d is above the %s ceiling of %d: raise the setting with `pose settings set %s %d --apply`, or ask for fewer groups", reviewBatchParallel, posemodel.SettingReviewBatchParallelGroups, ceiling, posemodel.SettingReviewBatchParallelGroups, reviewBatchParallel)
	}
	return reviewBatchParallel, nil
}

// batchDispatchResult is a finished dispatch of a parallel pass.
type batchDispatchResult struct {
	job         int
	code        int
	out, errOut string
}

// dispatchGroupsInParallel runs the jobs' dispatches, at most parallel at
// once, each as its own pose process in the batch worktree. Only this
// goroutine touches the batch record. A dispatch that reached a usage limit
// keeps every job not yet started from starting; the ones under way run to
// their end (R4). It reports whether a limit was reached.
func dispatchGroupsInParallel(root, wt string, b *reviewBatch, jobs []batchGroupJob, parallel int, progress interface{ Hint(string) }) (bool, error) {
	exe, err := batchChildExecutable()
	if err != nil {
		return false, fmt.Errorf("the parallel dispatch needs the pose command: %w", err)
	}
	b.Parallel = parallel
	b.Running = nil
	// A signal to this process stops the children it started before the
	// batch lock is released: nothing more starts, every child's process
	// group is ended, and the pass waits for them (batch round 26, F01).
	ctx, stopSignals := batchSignalContext()
	defer stopSignals()
	// Closed before stopSignals cancels ctx on return: an ordinary end of
	// the pass is never taken for a signal.
	ended := make(chan struct{})
	defer close(ended)
	batchChildren.reset()
	go func() {
		select {
		case <-ended:
		case <-ctx.Done():
			select {
			case <-ended:
			default:
				batchChildren.stopAll()
			}
		}
	}()
	signalled := func() bool { return ctx.Err() != nil }
	results := make(chan batchDispatchResult)
	next, running, limitReached := 0, 0, false
	var saveErr error
	// absorb records a dispatch's end; a usage limit it reached keeps every
	// group not yet started from starting.
	absorb := func(r batchDispatchResult) {
		running--
		job := &jobs[r.job]
		job.code, job.out, job.errOut = r.code, r.out, r.errOut
		name := b.Groups[job.group].Name
		b.Running = slices.DeleteFunc(b.Running, func(n string) bool { return n == name })
		if !limitReached {
			if limited, unreadable := dispatchReachedLimit(wt, r.out); limited {
				limitReached = true
				if unreadable != nil {
					progress.Hint("pose review batch: the review ledger could not be read after " + name + " (" + unreadable.Error() + "); no other group starts until it can rule out a usage limit")
				} else {
					progress.Hint("pose review batch: " + name + " reached the usage limit; no other group starts")
				}
			}
		}
	}
	// drain absorbs every dispatch that already ended.
	drain := func() {
		for {
			select {
			case r := <-results:
				absorb(r)
			default:
				return
			}
		}
	}
	for next < len(jobs) || running > 0 {
		for !limitReached && !signalled() && running < parallel && next < len(jobs) {
			// A dispatch that ended while the last results were handled
			// is absorbed before a group is admitted: a limit it reached
			// keeps the slot empty (batch round 27, parallel N2).
			drain()
			if limitReached || signalled() || running >= parallel {
				break
			}
			job := &jobs[next]
			g := b.Groups[job.group]
			job.started = true
			b.Running = append(b.Running, g.Name)
			if err := saveBatch(root, b); err != nil {
				// The dispatches already started still end before the
				// error is returned: their records are the batch's.
				limitReached = true
				for ; running > 0; running-- {
					r := <-results
					jobs[r.job].code, jobs[r.job].out, jobs[r.job].errOut = r.code, r.out, r.errOut
				}
				b.Running = nil
				return true, err
			}
			progress.Hint("pose review batch: reviewing group " + g.Name + " (" + strings.Join(job.pending, ", ") + ")")
			go func(index int, args []string) {
				code, out, errOut := batchDispatchChild(exe, wt, args...)
				results <- batchDispatchResult{job: index, code: code, out: out, errOut: errOut}
			}(next, job.args)
			next++
			running++
		}
		// After a limit nothing more starts: once the dispatches under way
		// end, the pass ends.
		if running == 0 {
			break
		}
		// Every dispatch that already ended is received before a slot is
		// refilled: a limit one of them reached keeps the next group from
		// starting (batch round 26, F03).
		absorb(<-results)
		batchAfterReceive()
		drain()
		// A record that cannot be saved stops admission: the dispatches
		// under way end, and the first failure is the pass's error (batch
		// round 27, N6).
		if err := saveBatch(root, b); err != nil {
			if saveErr == nil {
				saveErr = err
			}
			limitReached = true
			if running == 0 {
				return limitReached, saveErr
			}
		}
		batchAfterHandle()
	}
	b.Running = nil
	if saveErr != nil {
		if err := saveBatch(root, b); err != nil {
			return true, err
		}
		return true, saveErr
	}
	if signalled() {
		if err := saveBatch(root, b); err != nil {
			return true, err
		}
		return true, errBatchSignalled
	}
	return limitReached, saveBatch(root, b)
}

// batchAfterReceive runs after a pass receives a dispatch's end; tests
// stand in for a dispatcher busy while other dispatches end.
var batchAfterReceive = func() {}

// batchAfterHandle runs after a pass handled and recorded the ends it
// received; tests stand in for a slow publication.
var batchAfterHandle = func() {}

// errBatchSignalled is returned when a signal stopped a parallel pass.
var errBatchSignalled = errors.New("a signal stopped the parallel dispatch: its children were stopped before the batch was released; `pose review batch run` resumes the interrupted runs")

// batchSignalContext is cancelled when this process is asked to stop.
var batchSignalContext = func() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// batchChildRegistry holds the children a parallel pass started.
type batchChildRegistry struct {
	mu      sync.Mutex
	stopped bool
	cmds    map[*exec.Cmd]chan struct{}
}

var batchChildren = &batchChildRegistry{cmds: map[*exec.Cmd]chan struct{}{}}

// batchChildGrace is how long a stopped child has to end its own
// descendants before its group is killed.
var batchChildGrace = 20 * time.Second

// start starts cmd in its own process group, unless the pass was stopped.
func (r *batchChildRegistry) start(cmd *exec.Cmd) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return errBatchSignalled
	}
	setProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	r.cmds[cmd] = make(chan struct{})
	return nil
}

func (r *batchChildRegistry) done(cmd *exec.Cmd) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if ended, ok := r.cmds[cmd]; ok {
		close(ended)
		delete(r.cmds, cmd)
	}
}

// stopAll asks every running child to stop and kills the group of one that
// has not ended within the grace. A child is a pose dispatch whose review
// adapter runs in a process group of its own: killing only the child's group
// would leave the adapter running, so the child is first told to stop, which
// makes it end the adapter's group itself (batch round 27, N1).
func (r *batchChildRegistry) stopAll() {
	r.mu.Lock()
	r.stopped = true
	running := make(map[*exec.Cmd]chan struct{}, len(r.cmds))
	for cmd, ended := range r.cmds {
		running[cmd] = ended
		_ = terminateProcessGroup(cmd)
	}
	r.mu.Unlock()
	deadline := time.After(batchChildGrace)
	for cmd, ended := range running {
		select {
		case <-ended:
		case <-deadline:
			deadline = closedTimeChannel
			_ = killProcessGroup(cmd)
		}
	}
}

// closedTimeChannel is ready at once: after the grace, the remaining
// children are killed without another wait.
var closedTimeChannel = func() <-chan time.Time {
	c := make(chan time.Time)
	close(c)
	return c
}()

// reset readies the registry for another pass.
func (r *batchChildRegistry) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopped = false
}

// batchChildStep runs one pose command as its own process in dir.
func batchChildStep(exe, dir string, args ...string) (int, string, string) {
	cmd := exec.Command(exe, args...)
	cmd.Dir = dir
	out, errOut := &batchCapture{limit: batchStepOutputLimit}, &batchCapture{limit: batchStepOutputLimit}
	cmd.Stdout, cmd.Stderr = out, errOut
	err := batchChildren.start(cmd)
	if err == nil {
		err = cmd.Wait()
		batchChildren.done(cmd)
	}
	code := 0
	if err != nil {
		code = 1
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() > 0 {
			code = exit.ExitCode()
		} else {
			errOut.Write([]byte("\n" + err.Error()))
		}
	}
	if out.truncated || errOut.truncated {
		return max(code, 1), out.String(), errOut.String() + "\nthe output of pose " + strings.Join(args, " ") + " exceeded " + strconv.Itoa(batchStepOutputLimit) + " bytes and was cut"
	}
	return code, out.String(), errOut.String()
}

// dispatchReachedLimit tells whether a group's dispatch stopped at the
// agent's usage limit: a member it did not start for the limit, or a run it
// reported whose interruption is the limit.
//
// An unreadable ledger cannot rule a limit out: it stops the pass too, and
// the read error is returned so the hint names it rather than a quota
// (batch round 26, F08).
func dispatchReachedLimit(wt, out string) (bool, error) {
	reported := parseGroupDispatch(out)
	var runs []posemodel.ReviewRun
	for _, m := range reported.Members {
		if strings.Contains(m.Reason, "usage limit") {
			return true, nil
		}
		if m.Result.Run == "" {
			continue
		}
		if runs == nil {
			ledger, err := batchLedger(wt)
			if err != nil {
				return true, err
			}
			runs = ledger
		}
		for _, run := range runs {
			if run.RunID == m.Result.Run && run.Interruption != nil && run.Interruption.Cause == "usage-limit" {
				return true, nil
			}
		}
	}
	return false, nil
}
