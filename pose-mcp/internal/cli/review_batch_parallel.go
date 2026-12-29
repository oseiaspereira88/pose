package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
	posemodel "github.com/harne8/pose-mcp/internal/pose"
	settingapi "github.com/harne8/pose-mcp/internal/settings"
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
	group   int
	pending []string
	// received says the dispatch's end reached the pass.
	received    bool
	args        []string
	started     bool
	startedAt   time.Time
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
	// A ceiling of one that is the fallback for an unusable setting is
	// named as that, not as a configured ceiling (batch round 28,
	// Round3CeilingDiagnostic).
	if err != nil && problem != "" {
		err = fmt.Errorf("%w; the ceiling is the fallback because %s", err, problem)
	}
	return n, problem, err
}

func batchParallelismWithin(ceiling int) (int, error) {
	if reviewBatchParallel == 0 {
		return ceiling, nil
	}
	if reviewBatchParallel > ceiling {
		return 0, fmt.Errorf("--parallel %d is above the %s ceiling of %d: raise the setting with `pose settings set %s %d --apply`, or ask for fewer groups", reviewBatchParallel, settingapi.SettingReviewBatchParallelGroups, ceiling, settingapi.SettingReviewBatchParallelGroups, reviewBatchParallel)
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
	// The children are recorded where the next run and finish look for
	// them; a pass that cannot record them dispatches nothing (batch round
	// 30, Registry5).
	childDir, err := batchChildrenDir(root)
	if err != nil {
		return false, fmt.Errorf("the batch cannot record its children, so it dispatches nothing: %w", err)
	}
	ended := make(chan struct{})
	watched := make(chan struct{})
	batchChildren.reset(childDir)
	// The signal watcher is joined before the registry is reset and the
	// lock released: a stop under way finishes recording survivors first
	// (batch round 30, Join5).
	defer func() {
		close(ended)
		<-watched
		batchChildren.reset("")
	}()
	go func() {
		defer close(watched)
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
	// Buffered for every group: a dispatch that ends after the pass stopped
	// waiting never blocks on a send no one receives (batch round 42, runs
	// N177).
	results := make(chan batchDispatchResult, len(jobs))
	next, running, limitReached := 0, 0, false
	var saveErr error
	// absorb records a dispatch's end; a usage limit it reached keeps every
	// group not yet started from starting.
	absorbed := 0
	absorb := func(r batchDispatchResult) {
		absorbed++
		running--
		job := &jobs[r.job]
		job.received = true
		job.code, job.out, job.errOut = r.code, r.out, r.errOut
		name := b.Groups[job.group].Name
		b.Running = slices.DeleteFunc(b.Running, func(n string) bool { return n == name })
		// A dispatch that left processes no one verified ended stops
		// admission (batch round 35, runs Slot10).
		if !limitReached && batchChildren.hasUnresolved() {
			limitReached = true
			progress.Hint("pose review batch: " + name + " left review processes that cannot be verified ended; no other group starts")
		}
		if !limitReached {
			if limited, unreadable := dispatchOutcomeReachedLimit(wt, r.out, job.pending, job.startedAt); limited {
				limitReached = true
				if unreadable != nil {
					progress.Hint("pose review batch: the outcome of " + name + " could not be confirmed (" + unreadable.Error() + "); no other group starts until it can rule out a usage limit")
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
			// A dispatch that ended while the record was saved is absorbed
			// before the launch: the admission is withdrawn when it reached a
			// limit (batch round 28, Round3Admission).
			batchAfterAdmissionSave()
			before := absorbed
			drain()
			if limitReached || signalled() {
				job.started = false
				b.Running = slices.DeleteFunc(b.Running, func(n string) bool { return n == g.Name })
				if err := saveBatch(root, b); err != nil && saveErr == nil {
					saveErr = err
				}
				break
			}
			// A dispatch absorbed after the admission was saved left the
			// running list only in memory: the corrected list is saved
			// before this pass waits again, so status does not show the
			// ended group running (batch round 33, N9).
			// A correction that cannot be saved stops admission as any
			// failed save does: the group is withdrawn before it starts
			// (batch round 34, N4).
			if absorbed != before {
				if err := saveBatch(root, b); err != nil {
					if saveErr == nil {
						saveErr = err
					}
					limitReached = true
					job.started = false
					b.Running = slices.DeleteFunc(b.Running, func(n string) bool { return n == g.Name })
					break
				}
			}
			job.startedAt = core.SystemClock().Now()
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
		// A stop that left a child running, its hold not written, does not
		// wait for that child: it may ignore the stop, and the pass would
		// never end. Its PID is said at once, its own record stands for the
		// next run, and the groups whose end was not received are reported
		// as left running (batch round 35, runs Stop10).
		select {
		case r := <-results:
			absorb(r)
		case <-batchChildren.abandonedChannel():
			pids := batchChildren.unheldChildren()
			// Whether it was killed through its handle only or not killed at
			// all, its end is unconfirmed, and the messages say no more
			// (batch round 39, runs N147).
			progress.Hint("pose review batch: the stop could not confirm that pid " + joinPIDs(pids) + " and what it started ended; the pass ends without waiting for it")
			for i := range jobs {
				if jobs[i].started && !jobs[i].received {
					jobs[i].code, jobs[i].errOut = 1, "the dispatch's end was not confirmed by the stop (pid "+joinPIDs(pids)+"); its record stands for the next run"
				}
			}
			b.Running = nil
			if err := saveBatch(root, b); err != nil {
				return true, err
			}
			return true, fmt.Errorf("%w; the forced stop could not confirm that pid %s and what it started ended, so its record stands: check it, then run pose review batch run to resume the interrupted runs", errBatchSignalled, joinPIDs(pids))
		}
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
		if unheld := batchChildren.unheldChildren(); len(unheld) > 0 {
			pids := make([]string, len(unheld))
			for i, pid := range unheld {
				pids[i] = strconv.Itoa(pid)
			}
			return true, fmt.Errorf("%w; the forced stop could not confirm that pid %s and what it started ended, so its record stands: check it, then run pose review batch run to resume the interrupted runs", errBatchSignalled, strings.Join(pids, ", "))
		}
		return true, errBatchStoppedCleanly
	}
	// A dispatch that left review processes this pass could not verify
	// ended is not settled, committed or closed over: the pass ends with
	// its own error once the others drained (batch round 36, runs
	// Unresolved11).
	if batchChildren.hasUnresolved() {
		if err := saveBatch(root, b); err != nil {
			return true, err
		}
		return true, errBatchUnresolved
	}
	return limitReached, saveBatch(root, b)
}

// errBatchUnresolved ends a pass that left review processes it could not
// verify ended.
var errBatchUnresolved = errors.New("a dispatch left review processes this pass could not verify ended, so nothing was settled, committed or closed: check the records in the batch children directory, remove those whose processes ended, and run again")

// batchAfterAdmissionSave runs after an admission's record is saved and
// before the dispatch launches; tests widen the window with it.
var batchAfterAdmissionSave = func() {}

// batchAfterReceive runs after a pass receives a dispatch's end; tests
// stand in for a dispatcher busy while other dispatches end.
var batchAfterReceive = func() {}

// batchAfterHandle runs after a pass handled and recorded the ends it
// received; tests stand in for a slow publication.
var batchAfterHandle = func() {}

// errBatchSignalled is returned when a signal stopped a parallel pass.
// It claims nothing about the children: a stop that confirmed they ended
// says so, and one that could not says which stand (batch round 40, runs
// N157).
var errBatchSignalled = errors.New("a signal stopped the parallel dispatch")

// errBatchStoppedCleanly is errBatchSignalled once the stop confirmed
// every child ended.
var errBatchStoppedCleanly = fmt.Errorf("%w: its children were stopped before the batch was released; `pose review batch run` resumes the interrupted runs", errBatchSignalled)

// batchSignalContext is cancelled when this process is asked to stop.
var batchSignalContext = func() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// batchChildRegistry holds the children a parallel pass started.
type batchChildRegistry struct {
	mu      sync.Mutex
	stopped bool
	cmds    map[*exec.Cmd]chan struct{}
	// dir keeps a record of each running child beside the batch lock, so a
	// later run that finds the lock free still sees children a forced exit
	// left behind (batch round 28, Round3Ownership).
	dir string
	// held are the children whose record stays when they end: they are
	// being killed, and their record lists the descendants that must end
	// before it goes (batch round 33, N2).
	held map[int]bool
	// starts are the lives the children were recorded with: a record is
	// removed only while it still names that life (batch round 40, runs
	// N152).
	starts map[*exec.Cmd]string
	// unheld are the children a stop could not hold and so left running,
	// asked to stop (batch round 34, runs N1).
	unheld []int
	// reap orders a child's reaping against its signalling: a child seen
	// exited, still unreaped, is marked in exited under it before its wait
	// reaps it, and a stop signals only unmarked children while holding it,
	// so a numeric PID or group it signals is never one reused after the
	// reap (batch round 34, runs N5).
	reap sync.Mutex
	// handleOnly marks a child whose wait reaps with no prior exit mark:
	// it is signalled through its process handle only.
	handleOnly map[*exec.Cmd]bool
	exited     map[*exec.Cmd]bool
	// unresolved says a dispatch left review processes this pass could not
	// verify ended: no other group starts (batch round 35, runs Slot10).
	unresolved bool
	// abandoned is closed once a stop left a child running it could not
	// hold: the pass stops waiting for it (batch round 35, runs Stop10).
	abandoned     chan struct{}
	abandonedOnce sync.Once
}

// abandonedChannel is closed once a stop left a child it could not hold.
func (r *batchChildRegistry) abandonedChannel() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.abandoned == nil {
		r.abandoned = make(chan struct{})
	}
	return r.abandoned
}

// joinPIDs lists pids for a message.
func joinPIDs(pids []int) string {
	out := make([]string, len(pids))
	for i, pid := range pids {
		out[i] = strconv.Itoa(pid)
	}
	return strings.Join(out, ", ")
}

// batchWaitExitedNoReap is waitExitedNoReap, replaceable by a test.
var batchWaitExitedNoReap = waitExitedNoReap

// wait waits for cmd, a child this registry started, and reports its end.
func (r *batchChildRegistry) wait(cmd *exec.Cmd) error {
	// The child is marked before its reap whether or not the wait without
	// reaping could be made: a failed one fails closed, and a stop never
	// signals a PID the reap may already have freed (batch round 35, runs
	// Life10).
	// Only an exit the wait without reaping saw is marked: where it cannot
	// be made (other platforms, a failed waitid), a live child is never
	// taken for exited, which would skip its stop and wait on it forever
	// (batch round 36, runs Wait11).
	if batchWaitExitedNoReap(cmd.Process.Pid) {
		r.reap.Lock()
		if r.exited == nil {
			r.exited = map[*exec.Cmd]bool{}
		}
		r.exited[cmd] = true
		r.reap.Unlock()
	} else {
		// Without a wait that leaves the child unreaped, its reap can come
		// at any moment: a stop then signals the child only through its
		// process handle, which refuses a reaped one, never the numeric
		// group a later process may reuse (batch round 37, runs Signal12).
		r.reap.Lock()
		if r.handleOnly == nil {
			r.handleOnly = map[*exec.Cmd]bool{}
		}
		r.handleOnly[cmd] = true
		r.reap.Unlock()
	}
	err := core.SystemProcesses().Wait(cmd)
	r.done(cmd)
	r.reap.Lock()
	delete(r.exited, cmd)
	delete(r.handleOnly, cmd)
	r.reap.Unlock()
	return err
}

// hasExited tells whether cmd was seen exited; the caller holds r.reap.
func (r *batchChildRegistry) hasExited(cmd *exec.Cmd) bool { return r.exited[cmd] }

// unheldChildren returns the children the last stop left running.
func (r *batchChildRegistry) unheldChildren() []int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.unheld)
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
		return errBatchStoppedCleanly
	}
	setProcessGroup(cmd)
	bindChildLifetime(cmd)
	// The child waits at a gate until it is registered: a pass that dies
	// between the start and the record closes the gate unopened, and the
	// child ends without doing any work no record shows (batch round 32,
	// N2).
	// Windows passes no extra descriptor to a child: there the record
	// still precedes the registration, without the gate.
	var gate, release *os.File
	if runtime.GOOS != "windows" {
		var err error
		if gate, release, err = os.Pipe(); err != nil {
			return err
		}
		if cmd.Env == nil {
			cmd.Env = os.Environ()
		}
		cmd.Env = append(cmd.Env, batchChildGateEnv+"="+strconv.Itoa(3+len(cmd.ExtraFiles)))
		// The dispatch records its review process beside the child's own
		// record while it runs (batch round 32, runs N1).
		if r.dir != "" {
			cmd.Env = append(cmd.Env, posemodel.BatchChildrenDirEnv+"="+r.dir)
		}
		cmd.ExtraFiles = append(cmd.ExtraFiles, gate)
	}
	if err := core.SystemProcesses().Start(cmd); err != nil {
		if gate != nil {
			gate.Close()
			release.Close()
		}
		return err
	}
	if gate != nil {
		gate.Close()
	}
	// A child that cannot be recorded is stopped before it does any work
	// the next run could not see (batch round 30, Registry5).
	start := ""
	if r.dir != "" {
		var err error
		start, err = writeBatchChildRecord(r.dir, cmd.Process.Pid)
		if err != nil {
			if release != nil {
				release.Close()
			}
			_ = killProcessGroup(cmd)
			_ = core.SystemProcesses().Wait(cmd)
			return fmt.Errorf("the child could not be recorded, so it was stopped: %w", err)
		}
	}
	r.cmds[cmd] = make(chan struct{})
	if r.starts == nil {
		r.starts = map[*exec.Cmd]string{}
	}
	r.starts[cmd] = start
	if release != nil {
		_, _ = release.Write([]byte{1})
		release.Close()
	}
	return nil
}

// batchChildGateEnv names the descriptor a batch child reads its start
// from: one byte once the pass registered it, end of file if it never will.
const batchChildGateEnv = "POSE_BATCH_CHILD_GATE"

// awaitBatchChildGate holds a batch child until its pass registered it. It
// reports false when the gate closed without the byte: the pass that
// started it ended before recording it.
func awaitBatchChildGate() bool {
	value, ok := os.LookupEnv(batchChildGateEnv)
	if !ok {
		return true
	}
	_ = os.Unsetenv(batchChildGateEnv)
	return readBatchChildGate(value)
}

func readBatchChildGate(value string) bool {
	fd, err := strconv.Atoi(value)
	if err != nil || fd < 3 {
		return false
	}
	gate := os.NewFile(uintptr(fd), "batch-child-gate")
	if gate == nil {
		return false
	}
	defer gate.Close()
	var b [1]byte
	n, _ := gate.Read(b[:])
	return n == 1 && b[0] == 1
}

func (r *batchChildRegistry) done(cmd *exec.Cmd) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if ended, ok := r.cmds[cmd]; ok {
		close(ended)
		delete(r.cmds, cmd)
	}
	if r.dir != "" && cmd.Process != nil && !r.held[cmd.Process.Pid] {
		_ = posemodel.RemoveBatchRecordOf(r.dir, cmd.Process.Pid, r.starts[cmd], false)
		delete(r.starts, cmd)
	}
}

// holdForKill keeps cmd's record when it ends and rewrites it to list the
// descendants about to be killed; false when that record cannot be kept.
func (r *batchChildRegistry) holdForKill(cmd *exec.Cmd, descendants []processHandle) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.dir == "" {
		return true
	}
	if r.held == nil {
		r.held = map[int]bool{}
	}
	pid := cmd.Process.Pid
	r.held[pid] = true
	start, ok := r.starts[cmd]
	if !ok {
		start = processStartTime(pid)
	}
	rec := batchChildRecord{PID: pid, Start: start}
	for _, d := range descendants {
		rec.Descendants = append(rec.Descendants, batchChildRecord{PID: d.pid, Start: d.start})
	}
	return writeBatchChildRecordValue(r.dir, rec) == nil
}

// release removes a held child's record once its descendants are verified
// ended.
func (r *batchChildRegistry) release(cmd *exec.Cmd) {
	r.mu.Lock()
	defer r.mu.Unlock()
	pid := cmd.Process.Pid
	delete(r.held, pid)
	if r.dir != "" {
		_ = posemodel.RemoveBatchRecordOf(r.dir, pid, r.starts[cmd], false)
	}
	delete(r.starts, cmd)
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
	r.reap.Lock()
	for cmd, ended := range r.cmds {
		running[cmd] = ended
		switch {
		case r.hasExited(cmd):
		case r.handleOnly[cmd]:
			_ = terminateProcessOnly(cmd)
		default:
			_ = terminateProcessGroup(cmd)
		}
	}
	r.reap.Unlock()
	r.mu.Unlock()
	deadline := time.After(batchChildGrace)
	for cmd, ended := range running {
		select {
		case <-ended:
		case <-deadline:
			deadline = closedTimeChannel
			// An already ended child is not killed: the closed deadline
			// and its end can both be ready (batch round 34, runs N5).
			select {
			case <-ended:
				continue
			default:
			}
			// The child stays unreaped while it is read and signalled. Its
			// end is read again under the reap lock: a wait that reaped it
			// since the check above closed ended before it released the
			// mark (batch round 35, runs Life10).
			r.reap.Lock()
			select {
			case <-ended:
				r.reap.Unlock()
				continue
			default:
			}
			if r.hasExited(cmd) {
				r.reap.Unlock()
				// Bounded: an exited child is reaped at once, and one whose
				// reap does not come is left recorded (batch round 36, runs
				// Wait11).
				select {
				case <-ended:
				case <-time.After(batchChildGrace):
					r.leaveRunning(cmd.Process.Pid)
				}
				continue
			}
			// The child's descendants are read before it is killed: its
			// adapter runs in a group of its own, and once the child dies
			// it is reparented out of reach. Each is killed with its group
			// and its end verified; a survivor stays recorded, so the next
			// run does not settle over it (batch round 28,
			// Round3Ownership).
			// A child whose wait may reap it at any moment has no stable
			// pid to scan: a reused one would hand over another tree. It
			// is killed through its handle only, its descendants are not
			// signalled, and its record stays for the next run to check
			// (batch round 38, runs Tree13).
			if r.handleOnly[cmd] {
				_ = cmd.Process.Kill()
				r.reap.Unlock()
				r.leaveRunning(cmd.Process.Pid)
				continue
			}
			descendants, complete := processDescendantsScan(cmd.Process.Pid)
			// A scan that could not read every process may have missed a
			// descendant: the child is not killed, since once it died
			// nothing would list what it left. It stays asked to stop, its
			// record standing, and the pass says so (batch round 35, runs
			// Scan10).
			if !complete && processDescendantsScanned {
				r.reap.Unlock()
				r.leaveRunning(cmd.Process.Pid)
				continue
			}
			owned := map[int]bool{cmd.Process.Pid: true}
			for _, d := range descendants {
				owned[d.pid] = true
			}
			// The child's record lists them before anything is killed and
			// stays until they are verified ended: a survivor that cannot
			// be recorded later still keeps a record (batch round 33, N2).
			// A child whose hold cannot be written is not killed: once it
			// died, nothing durable would list the descendants it leaves.
			// It stays asked to stop, its own record standing, and the pass
			// says so (batch round 34, runs N1).
			if !r.holdForKill(cmd, descendants) {
				r.reap.Unlock()
				r.leaveRunning(cmd.Process.Pid)
				continue
			}
			_ = killProcessGroup(cmd)
			// Only a process still the life the scan read, with its parent
			// link, is signalled, and its group only when every member of
			// it is owned (batch round 30, Kill5; batch round 32, N3).
			for _, d := range descendants {
				killOwnedProcess(d.pid, d.start, owned)
			}
			r.reap.Unlock()
			<-ended
			if r.recordSurvivors(descendants) {
				r.release(cmd)
			}
		}
	}
}

// leaveRunning records a child a stop asked to stop but could not kill,
// and releases the pass from waiting for it.
func (r *batchChildRegistry) leaveRunning(pid int) {
	r.mu.Lock()
	r.unheld = append(r.unheld, pid)
	if r.abandoned == nil {
		r.abandoned = make(chan struct{})
	}
	ch := r.abandoned
	r.mu.Unlock()
	r.abandonedOnce.Do(func() { close(ch) })
}

// processDescendantsScanned says whether this platform reads descendants:
// where it cannot, the kill goes on as before, by the child's group.
var processDescendantsScanned = runtime.GOOS == "linux"

// processHandle is a process as one scan read it: its PID and the start
// time that tells its life from a later one reusing the PID.
type processHandle struct {
	pid   int
	start string
}

// recordSurvivors waits briefly for killed descendants to end and records
// the ones still alive beside the batch lock.
func (r *batchChildRegistry) recordSurvivors(handles []processHandle) bool {
	until := core.SystemClock().Now().Add(2 * time.Second)
	for {
		alive := []processHandle{}
		for _, h := range handles {
			// The life the scan read, not whatever holds the PID now; a
			// handle without a start is taken as alive (batch round 32,
			// N3).
			if processAlive(h.pid, h.start) {
				alive = append(alive, h)
			}
		}
		if len(alive) == 0 {
			return true
		}
		if core.SystemClock().Now().After(until) {
			// Survivors keep the killed child's record too: it already
			// lists them, so a write that fails here loses nothing.
			// A survivor that already has a record, such as a review shim
			// its dispatch registered, keeps it: overwriting it would drop
			// the parent and shim marks that make its end need the shim's
			// confirmation (batch round 37, runs Proof12).
			if r.dir != "" {
				for _, h := range alive {
					if keepsOwnRecord(r.dir, h) {
						continue
					}
					_ = writeBatchChildRecordOf(r.dir, h)
				}
			}
			return false
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// keepsOwnRecord reports whether h's pid already has a record, or one that
// cannot be told absent: a survivor's record never replaces an existing or
// uncertain hold with a weaker one (batch round 38, runs Hold13).
func keepsOwnRecord(dir string, h processHandle) bool {
	_, err := os.Lstat(filepath.Join(dir, strconv.Itoa(h.pid)+".json"))
	return !errors.Is(err, fs.ErrNotExist)
}

// needsShimProof reports whether rec's end needs its shim's confirmation:
// a shim's, or a legacy dispatch record from a Linux engine, which always
// ran one.
func (rec batchChildRecord) needsShimProof() bool {
	if rec.Shim != nil {
		return *rec.Shim
	}
	return rec.Parent != 0 && runtime.GOOS == "linux"
}

// batchChildRecord is one child process a batch run started, by its pid and
// the start time that tells this life of the pid from a later one.
type batchChildRecord struct {
	PID   int    `json:"pid"`
	Start string `json:"start,omitempty"`
	// Descendants are the processes a child being killed had: its record
	// stands while any of them runs, so its removal never comes before
	// their end is verified (batch round 33, N2).
	Descendants []batchChildRecord `json:"descendants,omitempty"`
	// Parent is the dispatch that recorded this process, the review shim
	// it started (batch round 34, runs N2).
	Parent int `json:"parent,omitempty"`
	// Shim marks a process that is the review run shim: only its end needs
	// the shim's confirmation that its run's processes ended; a direct
	// adapter, as on Darwin, never writes one (batch round 37, runs
	// Darwin12).
	//
	// A dispatch record with no shim field was written by an engine from
	// before it, on Linux always under a shim: it keeps needing the
	// confirmation (batch round 38, runs Legacy13).
	Shim *bool `json:"shim,omitempty"`
}

// awaitLeftProcesses waits, after the dispatch pid ended, for the review
// processes it recorded and left running: a dispatch killed while its shim
// reaps the adapter keeps its slot until the shim ends, so the pass neither
// refills that slot nor settles the group over live work (batch round 34,
// runs N2). A stop of the pass ends the wait; the records stay for the
// next run to find.
func (r *batchChildRegistry) awaitLeftProcesses(pid int) error {
	r.mu.Lock()
	dir := r.dir
	r.mu.Unlock()
	if dir == "" {
		return nil
	}
	for {
		// What cannot be read is no proof the slot is free: the records
		// stay, admission stops and the group is not settled (batch round
		// 35, runs Slot10); a record removed meanwhile is a finished one.
		entries, err := os.ReadDir(dir)
		if err != nil {
			r.markUnresolved()
			return fmt.Errorf("the batch children records in %s could not be read (%v); the review processes this dispatch left cannot be verified ended", dir, err)
		}
		waiting := false
		var unresolved []string
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			path := filepath.Join(dir, e.Name())
			raw, err := readBatchChildRecord(path)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			// A record is its PID's only under that PID's name: a copy under
			// another name would retire, by its embedded PID, a record it
			// does not stand for (batch round 41, runs N167).
			var rec batchChildRecord
			if err != nil || json.Unmarshal(raw, &rec) != nil || rec.PID <= 0 || e.Name() != strconv.Itoa(rec.PID)+".json" {
				unresolved = append(unresolved, path+" cannot be read")
				continue
			}
			if rec.Parent != pid {
				continue
			}
			if processAlive(rec.PID, rec.Start) {
				waiting = true
				continue
			}
			// A shim that ended is proof of nothing until it confirmed
			// that every process of its run ended: one it timed out on
			// may have left the adapter's session running (batch round
			// 35, runs Proof10).
			if rec.needsShimProof() && !posemodel.BatchShimCleanedFor(dir, rec.PID, rec.Start) {
				unresolved = append(unresolved, "review process "+strconv.Itoa(rec.PID)+" ended without confirming its run's processes ended")
				continue
			}
			// Only the life judged here goes (batch round 40, runs N152),
			// and a record that stays is said, not taken for a freed slot
			// (batch round 40, runs N159).
			if err := posemodel.RemoveBatchRecordOf(dir, rec.PID, rec.Start, true); err != nil {
				unresolved = append(unresolved, "the record "+path+" of an ended review process cannot be removed: "+err.Error())
			}
		}
		if len(unresolved) > 0 {
			r.markUnresolved()
			return fmt.Errorf("%s; the records stay in %s until those processes are checked and the records removed", strings.Join(unresolved, "; "), dir)
		}
		r.mu.Lock()
		stopped := r.stopped
		r.mu.Unlock()
		if !waiting || stopped {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// markUnresolved stops admission: a dispatch left processes this pass
// cannot verify ended.
func (r *batchChildRegistry) markUnresolved() {
	r.mu.Lock()
	r.unresolved = true
	r.mu.Unlock()
}

// hasUnresolved tells whether a dispatch left processes this pass could not
// verify ended.
func (r *batchChildRegistry) hasUnresolved() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.unresolved
}

// batchChildrenDir is where root's batch keeps its child records.
func batchChildrenDir(root string) (string, error) {
	d, err := batchGitDir(root)
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "pose-batch-children"), nil
}

// writeBatchChildRecord records pid's current life and returns the start
// it recorded.
func writeBatchChildRecord(dir string, pid int) (string, error) {
	h := processHandle{pid: pid, start: processStartTime(pid)}
	return h.start, writeBatchChildRecordOf(dir, h)
}

// writeBatchChildRecordOf records h with the start time it was read with, so
// a survivor's record never binds a later process that reused its PID
// (batch round 32, N3).
func writeBatchChildRecordOf(dir string, h processHandle) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return writeBatchChildRecordValue(dir, batchChildRecord{PID: h.pid, Start: h.start})
}

func writeBatchChildRecordValue(dir string, rec batchChildRecord) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	// Published whole: a reader never sees a record half written (batch
	// round 36, runs Publish11). Never over another life's record, such as
	// a dead shim's that still lacks its confirmation: a dispatcher reusing
	// its PID is refused rather than registered over it (batch round 40,
	// runs N151).
	return posemodel.PublishBatchRecord(dir, rec.PID, rec.Start, raw)
}

// liveBatchChildren lists the recorded children of root's batch still
// running, and removes the records of the ended ones.
func liveBatchChildren(root string) ([]int, error) {
	dir, err := batchChildrenDir(root)
	if err != nil {
		return nil, err
	}
	// A dispatch that ended may have published its review process's hold
	// after the listing: once a pass removed an ended dispatch's record,
	// the directory is listed again, until a pass removes none (batch
	// round 38, runs Snapshot13).
	for {
		live, removedDispatch, err := liveBatchChildrenOnce(dir)
		if err != nil || !removedDispatch || len(live) > 0 {
			return live, err
		}
	}
}

// readBatchChildRecord reads a child record as every reader and writer of
// the records bounds it (batch round 39, runs N146; batch round 40, runs
// N153).
func readBatchChildRecord(path string) ([]byte, error) {
	return posemodel.ReadBatchRecord(path)
}

// afterBatchChildrenListing runs, in tests, after a listing of the records.
var afterBatchChildrenListing func()

// liveBatchChildrenOnce is one listing of dir's records: the live
// children, and whether the record of an ended dispatch was removed.
func liveBatchChildrenOnce(dir string) ([]int, bool, error) {
	removedDispatch := false
	entries, err := os.ReadDir(dir)
	if afterBatchChildrenListing != nil {
		afterBatchChildrenListing()
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	live := []int{}
	for _, e := range entries {
		// Only records: confirmations and staged writes are not (batch
		// round 36, runs Publish11).
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		raw, err := readBatchChildRecord(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		// A record that cannot be read is no proof its child ended: the
		// run refuses until it is looked at (batch round 30, Registry5).
		var rec batchChildRecord
		if json.Unmarshal(raw, &rec) != nil || rec.PID <= 0 || e.Name() != strconv.Itoa(rec.PID)+".json" {
			return nil, false, fmt.Errorf("the child record %s cannot be read; check that process and remove the record", path)
		}
		if processAlive(rec.PID, rec.Start) {
			live = append(live, rec.PID)
			continue
		}
		// A killed child's record stands while a descendant it listed runs
		// (batch round 33, N2).
		survivor := 0
		for _, d := range rec.Descendants {
			if d.PID > 0 && processAlive(d.PID, d.Start) {
				survivor = d.PID
				break
			}
		}
		if survivor != 0 {
			live = append(live, survivor)
			continue
		}
		// A review process a dispatch recorded ended without confirming
		// its run's processes ended: what it left is unknown, and the run
		// refuses until it is looked at (batch round 35, runs Proof10).
		if rec.needsShimProof() && !posemodel.BatchShimCleanedFor(dir, rec.PID, rec.Start) {
			return nil, false, fmt.Errorf("review process %d ended without confirming that the processes of its run ended; check for a reviewer left running, then remove %s", rec.PID, path)
		}
		// A record that stays is no progress: the error is returned rather
		// than the directory listed again, which would find it again for
		// ever under the batch lock (batch round 39, runs N142). Only the
		// life judged here goes, with its confirmation (batch round 40,
		// runs N152).
		if err := posemodel.RemoveBatchRecordOf(dir, rec.PID, rec.Start, rec.needsShimProof()); err != nil {
			return nil, false, fmt.Errorf("the record %s of an ended child cannot be removed: %w", path, err)
		}
		if rec.Parent == 0 {
			removedDispatch = true
		}
	}
	sort.Ints(live)
	return live, removedDispatch, nil
}

// closedTimeChannel is ready at once: after the grace, the remaining
// children are killed without another wait.
var closedTimeChannel = func() <-chan time.Time {
	c := make(chan time.Time)
	close(c)
	return c
}()

// reset readies the registry for another pass.
func (r *batchChildRegistry) reset(dir string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopped = false
	r.unheld = nil
	r.unresolved = false
	r.abandoned = make(chan struct{})
	r.abandonedOnce = sync.Once{}
	r.dir = dir
}

// batchChildStep runs one pose command as its own process in dir.
func batchChildStep(exe, dir string, args ...string) (int, string, string) {
	cmd := core.SystemProcesses().NewProcess(exe, args...)
	cmd.Dir = dir
	out, errOut := &batchCapture{limit: batchStepOutputLimit}, &batchCapture{limit: batchStepOutputLimit}
	cmd.Stdout, cmd.Stderr = out, errOut
	err := batchChildren.start(cmd)
	if err == nil {
		err = batchChildren.wait(cmd)
		if left := batchChildren.awaitLeftProcesses(cmd.Process.Pid); left != nil && err == nil {
			err = left
		} else if left != nil {
			errOut.Write([]byte("\n" + left.Error()))
		}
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
// dispatchOutcomeReachedLimit is dispatchReachedLimit for a report that may
// be missing or truncated: the outcome is then unknown, and the ledger is
// read for a usage-limit interruption a pending member's run recorded since
// the dispatch started; an unreadable ledger keeps admission stopped (batch
// round 28, Round3UnreadableResult).
func dispatchOutcomeReachedLimit(wt, out string, pending []string, since time.Time) (bool, error) {
	if len(out) >= batchStepOutputLimit && !json.Valid([]byte(out)) {
		return true, errors.New("truncated dispatch report")
	}
	if json.Valid([]byte(strings.TrimSpace(out))) || len(pending) == 0 {
		return dispatchReachedLimit(wt, out)
	}
	ledger, err := batchLedger(wt)
	if err != nil {
		return true, fmt.Errorf("the group's report is unreadable and the review ledger cannot be read: %w", err)
	}
	scopes := map[string]bool{}
	for _, slug := range pending {
		scopes["spec:"+strings.TrimPrefix(slug, "spec:")] = true
	}
	for _, run := range ledger {
		if !scopes[run.Scope] || run.Interruption == nil || run.Interruption.Cause != "usage-limit" {
			continue
		}
		if at, err := time.Parse(time.RFC3339Nano, run.StartedAt); err == nil && !since.IsZero() && at.Before(since.Add(-time.Second)) {
			continue
		}
		return true, nil
	}
	return false, nil
}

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
