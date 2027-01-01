//go:build !windows

package delegation

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

// taskRuntimeFixture runs a task with no project: every port is the test's.
func taskRuntimeFixture(t *testing.T, records string) (TaskRuntime, *[]string) {
	t.Helper()
	seen := &[]string{}
	note := func(s string) { *seen = append(*seen, s) }
	return TaskRuntime{
		Host:      Host{ProcessGroup: func() error { return nil }},
		Process:   TaskProcess{Processes: core.SystemProcesses(), Isolate: func(*exec.Cmd) {}, Terminate: func(*exec.Cmd) error { return nil }},
		RecordDir: func(bool) (string, error) { return records, nil },
		Create: func(path string, data []byte) error {
			note("create " + strings.TrimLeft(filepath.Ext(path), "."))
			f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = f.Write(data)
			return err
		},
		MarkActive: func(ReviewRun, context.CancelFunc) (func(...bool), *atomic.Bool, error) {
			note("mark")
			return func(...bool) { note("unmark") }, &atomic.Bool{}, nil
		},
		OwnRuntime: func(string) (func(), func(), error) {
			return func() { note("release") }, func() { note("ended") }, nil
		},
		Live:           func(string, string, []string, string, string, int64) (io.Writer, func()) { return nil, nil },
		ReadOutput:     func(path string, _ int64) ([]byte, error) { return os.ReadFile(path) },
		SaveSession:    func(string) (string, error) { return "sha256:session", nil },
		DraftAttempted: func(string) bool { return false },
		ExecutionCause: func(context.Context) string { return "" },
	}, seen
}

func taskPlanFixture(t *testing.T, script string) DelegationTaskPlan {
	t.Helper()
	policy := DelegationPolicy{Agents: map[string]DelegationAgent{"worker": {Vendor: "acme", Model: "model", Commands: map[string][]string{DelegationAccessWrite: {"sh", "-c", script, "{output}"}}}}}
	plan, err := PlanTask(policy, DelegationTaskRequest{Agent: "worker", Access: DelegationAccessWrite, Dir: t.TempDir(), Prompt: "do it"}, Host{ProcessGroup: func() error { return nil }}, func(string) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

// R1: a task runs, is seen while it runs and records itself through the ports
// alone; the record is the last file, and the marker outlives it.
func TestRunTaskRecordsThroughItsPorts(t *testing.T) {
	records := t.TempDir()
	rt, seen := taskRuntimeFixture(t, records)
	run, err := RunTask(context.Background(), taskPlanFixture(t, `printf done > "$0"; echo out; echo err >&2`), time.Now, rt)
	if err != nil || run.Status != ReviewRunCompleted || run.Output != "done" || run.ExitCode != 0 {
		t.Fatalf("run: %+v %v", run, err)
	}
	if got, want := strings.Join(*seen, ","), "mark,ended,create prompt,create transcript,create stderr,create json,release,unmark"; got != want {
		t.Fatalf("order: %s", got)
	}
	if out, err := os.ReadFile(filepath.Join(records, run.RunID+".transcript")); err != nil || string(out) != "out\n" {
		t.Fatalf("transcript: %q %v", out, err)
	}
}

// A runtime directory nobody owns is never run in, and the attempt is free
// again.
func TestRunTaskNeedsAnOwnedRuntime(t *testing.T) {
	rt, seen := taskRuntimeFixture(t, t.TempDir())
	rt.OwnRuntime = func(string) (func(), func(), error) { return nil, nil, errors.New("no owner") }
	ran := filepath.Join(t.TempDir(), "ran")
	if run, err := RunTask(context.Background(), taskPlanFixture(t, "touch "+ran), time.Now, rt); err == nil || run.RunID != "" {
		t.Fatalf("run: %+v %v", run, err)
	}
	if _, err := os.Lstat(ran); err == nil {
		t.Fatal("the agent ran")
	}
	if strings.Contains(strings.Join(*seen, ","), "create") || !strings.Contains(strings.Join(*seen, ","), "unmark") {
		t.Fatalf("effects: %v", *seen)
	}
}
