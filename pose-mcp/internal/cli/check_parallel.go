package cli

import (
	valcap "github.com/harne8/pose-mcp/internal/validate"

	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Per-spec gate work is independent, so it runs on several cores — and reports in
// the order it always did.
//
// `checkReviewCloseout` and `checkDeliveryContracts` each walk the repository's
// completed specs, and one spec's verdict never depends on another's. What made
// them slow was not that the reads were sequential but that each spec needs real
// work: a bundle preparation with Git reads. Caching removed the repetitions;
// nothing removes the remaining 116 distinct subjects, so the only lever left is
// doing them at the same time.
//
// Findings are buffered per item and replayed in item order. A gate whose output
// order depends on scheduling cannot be diffed between runs, and this repository
// relies on exactly that diff to prove a performance change did not alter a
// verdict — so parallelism is allowed to change when work happens and never what
// the gate prints, nor the order it prints it in.
//
// Safe because the per-item function touches no shared mutable state: Store carries
// only a root, the lookup tables in internal/pose are read-only, the two parse
// memos are mutex-guarded, and focusSurfaceGraph no longer writes through the
// graph it is handed — which is what lets one prebuilt graph serve every worker.
func (checker *nativeChecker) failOrWarnPerItem(count int, work func(i int) []string) {
	if count <= 0 {
		return
	}
	results := make([][]string, count)
	// The run's one choice is used as is; settings are read only by a
	// checker that made none (batch review round 7, N4).
	var workers int
	if checker.workers > 0 {
		workers = min(checker.workers, count)
	} else {
		workers = checkWorkerCountWithFiles(checker.fsys(), checker.root, count)
	}
	var next int64
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(atomic.AddInt64(&next, 1)) - 1
				if i >= count {
					return
				}
				results[i] = work(i)
			}
		}()
	}
	wg.Wait()
	for _, messages := range results {
		for _, message := range messages {
			checker.failOrWarn(message)
		}
	}
}

// checkWorkerCount resolves the pool size for one gate run.
//
// The default is the core count bounded by the available memory, and
// `POSE_CHECK_WORKERS` overrides it.
//
// The default was measured rather than assumed, and it survived: five runs each on a
// sixteen-core machine gave medians of 18.3s at four workers, 16.3s at eight and
// 16.8s at sixteen. Eight looked better than sixteen over two runs and does not over
// five — the ranges overlap, 0.49s apart — so the core count is left alone. Baking in
// a three-percent difference that noise explains would be worse than the knob.
//
// Past the core count it degrades, which is why there is no reason to raise it: the
// wall is flat at 18.7s for thirty-two and sixty-four workers while the summed item
// time nearly triples and the slowest item grows. The work is process spawning and
// CPU — 7,248 Git subprocesses in one run — not idle waiting, so extra workers
// contend instead of overlapping.
//
// The override exists because the right number is a property of the machine: a
// container pinned to fewer cores than the host reports, or an operator who wants the
// gate to leave room, had no way to say so.
//
// It is not a performance knob to tune per run. An unparseable or non-positive value
// is ignored rather than rejected, because a gate is the wrong place to fail over an
// environment variable.
func checkWorkerCount(count int) int {
	return checkWorkerCountIn("", count)
}

// checkWorkerCountIn also reads machine.jobs of root when it fixes a number
// (spec pose-machine-use-settings R3); auto and all keep every core that the
// available memory affords (spec pose-check-workers-fit-memory).
// POSE_CHECK_WORKERS still wins.
func checkWorkerCountIn(root string, count int) int {
	return checkWorkerCountWithFiles(nil, root, count)
}

// checkWorkerChoice is the check's worker count before it is clamped to the
// items of a phase, and where it came from (batch review, machine-use F3).
func checkWorkerChoice(files posemodel.Files, root string) (int, string) {
	// A valid override makes the setting irrelevant, so it is not read
	// (batch round 15, machine-use WorkerOverrideReadsSetting).
	if raw := strings.TrimSpace(os.Getenv("POSE_CHECK_WORKERS")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			return parsed, "POSE_CHECK_WORKERS"
		}
	}
	if root != "" {
		if choice := posemodel.SettingsReader(posemodel.Store{Root: root, FS: files}).MachineJobs(); choice.Mode == "fixed" {
			return choice.N, "setting machine.jobs"
		}
	}
	return memoryBoundCheckWorkers(checkResources())
}

// checkResources is what the check may use: the validation's own reading of
// cores, available memory and cgroup limits.
var checkResources = func() valcap.Resources {
	return valcap.EffectiveResources(os.ReadFile, runtime.NumCPU())
}

// checkWorkerMemory is what one worker of the check is allowed. Each closeout
// scope is an operation of its own that reads and keeps the review ledger it
// judges; on pose-dist (about 1 GB of review records, 29 specs in progress) a
// run peaked at 25 GB resident with sixteen workers and 6.4 GB with four,
// about 1.6 GB a worker, and the machine ran out of memory (spec
// pose-check-workers-fit-memory).
const checkWorkerMemory = 2 << 30

// memoryBoundCheckWorkers is every core, bounded by the memory available at
// checkWorkerMemory a worker, never below 8 or the core count where that is
// fewer; an unknown memory budget gets the floor.
func memoryBoundCheckWorkers(available valcap.Resources) (int, string) {
	workers, source := int(available.CPUs), "default: every core"
	if available.MemoryKnown {
		if byMemory := int(available.Memory / checkWorkerMemory); byMemory < workers {
			workers, source = byMemory, "default: available memory"
		}
	}
	// Without an established memory budget the floor is all the check takes.
	unknown := !available.MemoryKnown || available.Unresolved
	if unknown {
		workers, source = 0, "default: memory budget unknown"
	}
	// The operator's floor: never fewer than 8 workers, or every core where
	// there are fewer (spec pose-check-workers-fit-memory R1, D3). The
	// source names the floor whenever it raised the count, a memory that
	// affords no worker at all included, with the floor it applied (batch
	// round 34, F1).
	if floor := min(checkWorkerFloor, max(int(available.CPUs), 1)); workers < floor {
		if !unknown {
			source = fmt.Sprintf("default: floor of %d workers", floor)
		}
		workers = floor
	}
	return workers, source
}

// checkWorkerFloor is the fewest workers the default gives a machine with
// that many cores.
const checkWorkerFloor = 8

// checkWorkerCountWithFiles sizes the workers from the settings the check's
// own operation view reads, so a preview sized by staged settings checks
// those same settings (batch review F6).
func checkWorkerCountWithFiles(files posemodel.Files, root string, count int) int {
	workers, _ := checkWorkerChoice(files, root)
	if workers > count {
		workers = count
	}
	if workers < 1 {
		workers = 1
	}
	return workers
}
