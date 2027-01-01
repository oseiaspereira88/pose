package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/testgit"
)

// scheduleProbe replaces the group dispatch with one that records when each
// group starts and ends.
type scheduleProbe struct {
	root   string
	shown  []string
	mu     sync.Mutex
	active int
	most   int
	order  []string
}

func (p *scheduleProbe) dispatch(limitedGroup string) func(string, string, ...string) (int, string, string) {
	return func(_, _ string, args ...string) (int, string, string) {
		group := args[3]
		p.mu.Lock()
		p.active++
		p.most = max(p.most, p.active)
		p.order = append(p.order, "start "+group)
		// The batch record names the group under way while it runs (R5).
		if dir, err := batchGitDir(p.root); err == nil {
			if raw, err := os.ReadFile(batchRecordPath(dir, "b1")); err == nil && strings.Contains(string(raw), `"`+group+`"`) && strings.Contains(string(raw), `"running"`) {
				p.shown = append(p.shown, group)
			}
		}
		p.mu.Unlock()
		// The limited group ends first, as a run stopped by the limit does.
		if group != limitedGroup {
			time.Sleep(60 * time.Millisecond)
		}
		p.mu.Lock()
		p.active--
		p.order = append(p.order, "end "+group)
		p.mu.Unlock()
		if group == limitedGroup {
			return 0, `{"members":[{"scope":"spec:x","status":"not-started","reason":"the agent reached its usage limit on 2099-01-01T00:00:00Z"}]}`, ""
		}
		return 0, `{"members":[]}`, ""
	}
}

func scheduleBatch(t *testing.T, groups ...string) (string, *reviewBatch, []batchGroupJob) {
	t.Helper()
	dir := newGitRepo(t)
	b := &reviewBatch{ID: "b1"}
	var jobs []batchGroupJob
	for i, g := range groups {
		b.Groups = append(b.Groups, reviewBatchGroup{Name: g})
		jobs = append(jobs, batchGroupJob{group: i, pending: []string{g}, args: []string{"delegate", "review", "--group", g}})
	}
	return dir, b, jobs
}

type hints struct{ lines []string }

func (h *hints) Hint(s string) { h.lines = append(h.lines, s) }

// Spec pose-review-batch-runs-groups-in-parallel R2 and R4: with two slots
// two groups overlap and the third waits for a slot; with one none overlap;
// a limit in the first group keeps the groups not yet started from starting.
func TestBatchGroupsAreDispatchedUpToTheParallelism(t *testing.T) {
	old := batchDispatchChild
	t.Cleanup(func() { batchDispatchChild = old })
	batchChildExecutable = func() (string, error) { return "pose", nil }
	t.Cleanup(func() { batchChildExecutable = os.Executable })
	for _, tc := range []struct {
		parallel int
		most     int
		// {8, 3}: a ceiling above the batch's groups dispatches every group
		// and ends, as one equal to them does.
	}{{2, 2}, {1, 1}, {3, 3}, {8, 3}} {
		probe := &scheduleProbe{}
		batchDispatchChild = probe.dispatch("")
		root, b, jobs := scheduleBatch(t, "g1", "g2", "g3")
		probe.root = root
		limited, err := dispatchGroupsInParallel(root, root, b, jobs, tc.parallel, &hints{})
		if err != nil || limited {
			t.Fatalf("parallel %d: %v %v", tc.parallel, err, limited)
		}
		if probe.most != tc.most {
			t.Fatalf("R2: with %d slots %d groups ran at once: %v", tc.parallel, probe.most, probe.order)
		}
		for _, job := range jobs {
			if !job.started || job.out == "" {
				t.Fatalf("R2: a group was not dispatched or its result was lost: %+v", job)
			}
		}
		if len(probe.shown) != 3 {
			t.Fatalf("R5: the record did not name each group under way: %v", probe.shown)
		}
		if len(b.Running) != 0 || b.Parallel != tc.parallel {
			t.Fatalf("R5: the record after the pass: running %v parallel %d", b.Running, b.Parallel)
		}
	}
	probe := &scheduleProbe{}
	batchDispatchChild = probe.dispatch("g1")
	root, b, jobs := scheduleBatch(t, "g1", "g2", "g3")
	limited, err := dispatchGroupsInParallel(root, root, b, jobs, 2, &hints{})
	if err != nil || !limited {
		t.Fatalf("R4: the limit was not reported: %v %v", err, limited)
	}
	// g2 was admitted before g1's limit or withdrawn when the limit arrived
	// during its admission (batch round 28, Round3Admission); g3 never
	// starts.
	if !jobs[0].started || jobs[2].started {
		t.Fatalf("R4: after a limit a group not yet started started: %v", probe.order)
	}
}

// R1: --parallel lowers the setting for one run and never raises it.
func TestTheBatchParallelismIsBoundedByTheSetting(t *testing.T) {
	root := newGitRepo(t)
	t.Cleanup(func() { reviewBatchParallel = 0 })
	reviewBatchParallel = 0
	if n, err := batchParallelism(root, 5); err != nil || n != 1 {
		t.Fatalf("the default is not one group: %d %v", n, err)
	}
	if code, out, errOut := runPoseSplit(t, root, "settings", "set", "review.batch_parallel_groups", "3", "--apply"); code != 0 {
		t.Fatalf("settings set: %s %s", out, errOut)
	}
	if n, err := batchParallelism(root, 5); err != nil || n != 3 {
		t.Fatalf("the setting was not read: %d %v", n, err)
	}
	reviewBatchParallel = 2
	if n, err := batchParallelism(root, 5); err != nil || n != 2 {
		t.Fatalf("--parallel did not lower the setting: %d %v", n, err)
	}
	reviewBatchParallel = 4
	if _, err := batchParallelism(root, 5); err == nil || !strings.Contains(err.Error(), "ceiling of 3") {
		t.Fatalf("--parallel above the ceiling was not refused: %v", err)
	}
	// Spec pose-review-batch-parallelism-follows-its-groups R1: groups is
	// one dispatch per group of the batch.
	reviewBatchParallel = 0
	if code, out, errOut := runPoseSplit(t, root, "settings", "set", "review.batch_parallel_groups", "groups", "--apply"); code != 0 {
		t.Fatalf("R1: groups was refused: %s %s", out, errOut)
	}
	if n, err := batchParallelism(root, 7); err != nil || n != 7 {
		t.Fatalf("R1: groups did not follow the batch's groups: %d %v", n, err)
	}
	if n, err := batchParallelism(root, 0); err != nil || n != 1 {
		t.Fatalf("R1: a batch without groups dispatches one at a time: %d %v", n, err)
	}
	reviewBatchParallel = 3
	if n, err := batchParallelism(root, 7); err != nil || n != 3 {
		t.Fatalf("R1: --parallel did not lower groups: %d %v", n, err)
	}
	if code, _, _ := runPoseSplit(t, root, "settings", "set", "review.batch_parallel_groups", "all", "--apply"); code == 0 {
		t.Fatal("R1: a word other than groups was accepted")
	}
}

// R3: a parallel run reviews in pose processes of their own and settles
// each group in the batch as the serial run does.
func TestAParallelBatchRunSettlesAsTheSerialOne(t *testing.T) {
	exe := poseBinary(t)
	batchChildExecutable = func() (string, error) { return exe, nil }
	t.Cleanup(func() { batchChildExecutable = os.Executable })
	root := batchInstance(t, "")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	if code, out, errOut := runPoseSplit(t, root, "settings", "set", "review.batch_parallel_groups", "2", "--apply"); code != 0 {
		t.Fatalf("settings set: %s %s", out, errOut)
	}
	code, doc, out := runBatch(t, root, "run", "--agent", "approver")
	if code != 0 || doc.Batch.scope("beta").State != batchClosed || doc.Batch.Parallel != 2 || len(doc.Batch.Running) != 0 {
		t.Fatalf("R3: the parallel run: %d %s", code, out)
	}
	if _, sout, _ := runPoseSplit(t, root, "review", "batch", "status"); !strings.Contains(sout, "review_batch.parallel=2") {
		t.Fatalf("R5: status does not show the parallelism: %s", sout)
	}
	if log := batchLog(t, doc.Batch.Worktree, 3); log[1] != "chore(pose): close beta|beta" || log[2] != "chore(pose): record the batch review of spec:beta|batchspec" {
		t.Fatalf("R3: the records and the close were committed as %q", log)
	}
}

// Batch round 26, F01: a signal stops the children of a parallel pass
// before it returns, and nothing more starts.
func TestASignalStopsTheParallelChildren(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("process groups are a unix facility")
	}
	script := filepath.Join(t.TempDir(), "child.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexec sleep 30\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	oldExe, oldCtx := batchChildExecutable, batchSignalContext
	t.Cleanup(func() { batchChildExecutable, batchSignalContext = oldExe, oldCtx })
	batchChildExecutable = func() (string, error) { return script, nil }
	ctx, cancel := context.WithCancel(context.Background())
	batchSignalContext = func() (context.Context, context.CancelFunc) { return ctx, cancel }
	root, b, jobs := scheduleBatch(t, "g1", "g2", "g3")
	time.AfterFunc(300*time.Millisecond, cancel)
	start := time.Now()
	limited, err := dispatchGroupsInParallel(root, root, b, jobs, 2, &hints{})
	if !errors.Is(err, errBatchSignalled) || !limited {
		t.Fatalf("F01: the signal was not reported: %v %v", limited, err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Fatalf("F01: the pass waited %s for children a signal should have stopped", took)
	}
	if jobs[2].started {
		t.Fatal("F01: a group started after the signal")
	}
	if len(b.Running) != 0 {
		t.Fatalf("F01: the record still names groups under way: %v", b.Running)
	}
}

// Batch round 26, F03: a limit a dispatch reached while another one's end
// was being received keeps the next group from starting.
func TestALimitAlreadyReachedKeepsTheFreedSlotEmpty(t *testing.T) {
	oldDispatch, oldHook := batchDispatchChild, batchAfterReceive
	t.Cleanup(func() { batchDispatchChild, batchAfterReceive = oldDispatch, oldHook })
	var mu sync.Mutex
	started := []string{}
	batchDispatchChild = func(_, _ string, args ...string) (int, string, string) {
		group := args[3]
		mu.Lock()
		started = append(started, group)
		mu.Unlock()
		if group == "g2" {
			time.Sleep(150 * time.Millisecond)
			return 0, `{"members":[{"scope":"spec:x","status":"not-started","reason":"the agent reached its usage limit on 2099-01-01T00:00:00Z"}]}`, ""
		}
		// g1 ends after both admissions, so its end is received by the
		// pass's wait, not by an admission's drain (batch round 28,
		// Round3Admission).
		if group == "g1" {
			time.Sleep(50 * time.Millisecond)
		}
		return 0, `{"members":[]}`, ""
	}
	// g1 ends at once; while its end is handled g2 ends at the limit.
	first := true
	batchAfterReceive = func() {
		if first {
			first = false
			time.Sleep(300 * time.Millisecond)
		}
	}
	root, b, jobs := scheduleBatch(t, "g1", "g2", "g3")
	limited, err := dispatchGroupsInParallel(root, root, b, jobs, 2, &hints{})
	if err != nil || !limited {
		t.Fatalf("F03: the limit was not reported: %v %v", err, limited)
	}
	if jobs[2].started {
		t.Fatalf("F03: a group started after a limit already reached: %v", started)
	}
}

// Batch round 27, parallel N2: a dispatch that ends at its limit while the
// coordinator handles and records another one's end keeps the next group
// from starting.
func TestALimitReachedDuringPublicationKeepsTheSlotEmpty(t *testing.T) {
	oldDispatch, oldHook := batchDispatchChild, batchAfterHandle
	t.Cleanup(func() { batchDispatchChild, batchAfterHandle = oldDispatch, oldHook })
	var mu sync.Mutex
	started := []string{}
	batchDispatchChild = func(_, _ string, args ...string) (int, string, string) {
		group := args[3]
		mu.Lock()
		started = append(started, group)
		mu.Unlock()
		if group == "g2" {
			time.Sleep(150 * time.Millisecond)
			return 0, `{"members":[{"scope":"spec:x","status":"not-started","reason":"the agent reached its usage limit on 2099-01-01T00:00:00Z"}]}`, ""
		}
		// g1 ends after both admissions, so its end is received by the
		// pass's wait, not by an admission's drain (batch round 28,
		// Round3Admission).
		if group == "g1" {
			time.Sleep(50 * time.Millisecond)
		}
		return 0, `{"members":[]}`, ""
	}
	// g1 ends at once; g2 ends at the limit after g1's end was drained,
	// while it is still being recorded.
	first := true
	batchAfterHandle = func() {
		if first {
			first = false
			time.Sleep(300 * time.Millisecond)
		}
	}
	root, b, jobs := scheduleBatch(t, "g1", "g2", "g3")
	limited, err := dispatchGroupsInParallel(root, root, b, jobs, 2, &hints{})
	if err != nil || !limited {
		t.Fatalf("N2: the limit was not reported: %v %v", err, limited)
	}
	if jobs[2].started {
		t.Fatalf("N2: a group started after a limit reached during publication: %v", started)
	}
}

// Batch round 27, parallel N6: a batch record that cannot be saved while
// another dispatch runs stops admission and is the pass's error, even when
// a later save succeeds.
func TestAFailedIntermediateSaveIsReported(t *testing.T) {
	testgit.SkipUnlessModesBind(t)
	oldDispatch, oldReceive, oldHandle := batchDispatchChild, batchAfterReceive, batchAfterHandle
	t.Cleanup(func() { batchDispatchChild, batchAfterReceive, batchAfterHandle = oldDispatch, oldReceive, oldHandle })
	batchDispatchChild = func(_, _ string, args ...string) (int, string, string) {
		if args[3] == "g2" {
			time.Sleep(200 * time.Millisecond)
		}
		if args[3] == "g1" {
			time.Sleep(50 * time.Millisecond)
		}
		return 0, `{"members":[]}`, ""
	}
	root, b, jobs := scheduleBatch(t, "g1", "g2", "g3")
	dir, err := batchGitDir(root)
	if err != nil {
		t.Fatal(err)
	}
	first := true
	batchAfterReceive = func() {
		if first {
			os.Chmod(dir, 0o500)
		}
	}
	batchAfterHandle = func() {
		if first {
			first = false
			os.Chmod(dir, 0o755)
		}
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	_, err = dispatchGroupsInParallel(root, root, b, jobs, 2, &hints{})
	if err == nil {
		t.Fatal("N6: a failed save of the batch record was not reported")
	}
	if jobs[2].started {
		t.Fatal("N6: a group started after the batch record could not be saved")
	}
}

// Batch round 28, Round3CeilingDiagnostic: --parallel above a ceiling that
// is the fallback for an invalid setting names the setting's problem.
func TestAFallbackCeilingNamesTheSettingProblem(t *testing.T) {
	root := newGitRepo(t)
	t.Cleanup(func() { reviewBatchParallel = 0 })
	dir := filepath.Join(root, ".pose", "policy")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"schema_version":1,"values":{"review.batch_parallel_groups":"many"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	reviewBatchParallel = 3
	_, err := batchParallelism(root, 5)
	if err == nil || !strings.Contains(err.Error(), "fallback because") {
		t.Fatalf("Round3CeilingDiagnostic: the setting problem is missing: %v", err)
	}
}
