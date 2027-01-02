package validate

import (
	"context"
	"os"
	"path/filepath"
)

// Entry is one line of a validation run, in matrix order: a module heading, a
// check that does not run or a check to execute.
type Entry struct {
	// Module is the heading this entry prints; such an entry has no check.
	Module *ModulePlan
	Check  Check
	Dir    string
	// Skip is why the check does not run. Silent marks a check recorded in
	// order without a step line: out of scope, or carried.
	Skip                      string
	Silent, Isolated, Carried bool
	Result                    CheckResult
	// Record describes what a check that runs Go test slices recorded of the
	// tests it ran (spec pose-validate-derives-integration-checks R1).
	Record     RecordOutput
	RecordPath string

	recordDir *os.Root
	record    *testRecord
	done      chan struct{}
}

// resolveWhen evaluates the check's condition at the moment it would start,
// so an earlier check, finished by then, can decide it (review round 1, B1).
func (e *Entry) resolveWhen() {
	if e.Skip == "" {
		e.Skip = SkipReason(e.Dir, e.Check.When)
	}
}

// Worker runs the checks of one run.
type Worker[M, D any] struct {
	Runner     Runner
	Matrix     Matrix[M, D]
	ReadRecord RecordReader
	Getenv     func(string) string
}

func (w Worker[M, D]) execute(ctx context.Context, e *Entry) {
	runner := w.Runner
	runner.RecordPath = e.RecordPath
	runner.OnRecord = func(path string) {
		if record, ok := readTestRecord(w.ReadRecord, e.recordDir, path, &e.Record); ok {
			e.record = &record
		}
	}
	Execute(ctx, runner, e.Dir, e.Check, w.Matrix, &e.Result)
}

// Dispatch starts the entries in matrix order, up to jobs at a time; an
// exclusive check waits for the running ones and runs alone (spec
// pose-validate-concurrent-steps R1–R2). A cancelled run starts nothing more.
func (w Worker[M, D]) Dispatch(ctx context.Context, entries []*Entry, jobs int) {
	Dispatch(ctx, entries, jobs, Hooks[*Entry, testCoverage]{
		Eligible: func(e *Entry) bool { return e.Module == nil && !e.Silent && !e.Isolated },
		Plain:    func(e *Entry) bool { _, _, plain := plainGoTestSelection(e.Check, w.Getenv); return plain },
		SetRecord: func(e *Entry, path string, held *os.Root) {
			e.recordDir, e.RecordPath = held, path
			e.Record = RecordOutput{Class: "ephemeral", Owner: "validate-test-record/" + filepath.Base(path), Recovery: "run-check-directly"}
		},
		Exclusive: func(e *Entry) bool { return e.Check.Exclusive },
		Ready:     func(e *Entry) bool { e.resolveWhen(); return e.Skip == "" },
		Execute:   func(e *Entry) { w.execute(ctx, e) },
		Cancel:    func(e *Entry) { e.Result.MarkCancelled() },
		Finish: func(e *Entry) {
			if e.done != nil {
				close(e.done)
			}
		},
		Coverage: coverageOf,
		Derived:  func(e *Entry, c testCoverage) bool { return deriveFromSlices(e, c, w.Getenv) },
	})
}
