package delegation

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

func TestTaskProcessChecksTermination(t *testing.T) {
	if os.Getenv("POSE_TEST_PROCESS_CHILD") == "output" {
		fmt.Fprint(os.Stdout, "stdout")
		fmt.Fprint(os.Stderr, "stderr")
		os.Exit(0)
	}
	t.Parallel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	unconfirmed := errors.New("unconfirmed")
	isolated, terminated := false, 0
	p := TaskProcess{Processes: core.SystemProcesses(), Isolate: func(*exec.Cmd) { isolated = true },
		Terminate: func(cmd *exec.Cmd) error {
			if !isolated || cmd.WaitDelay != 5*time.Second {
				t.Fatal("missing process safeguards")
			}
			terminated++
			return unconfirmed
		}}
	var live bytes.Buffer
	c := Command{Argv: []string{exe, "-test.run=^TestTaskProcessChecksTermination$"}, Env: append(os.Environ(), "POSE_TEST_PROCESS_CHILD=output"), StreamBytes: 6, Live: &live}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	got := p.Run(ctx, cancel, c)
	if got.Err != nil || got.ExitCode != 0 || got.Overflow || !got.Started || got.TerminationError != unconfirmed || terminated != 1 || string(got.Stderr) != "stderr" || string(got.Stdout) != "stdout" || live.String() != "stdout" {
		t.Fatalf("run %+v", got)
	}
	c.Argv = []string{exe + ".absent"}
	got = p.Run(ctx, cancel, c)
	if got.Started || got.Err == nil || got.ExitCode != -1 || terminated != 2 {
		t.Fatalf("failed start %+v", got)
	}
}

func TestTaskProcessOverflowCancels(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p := TaskProcess{Processes: overflowProcess{core.SystemProcesses()}, Isolate: func(*exec.Cmd) {}, Terminate: func(*exec.Cmd) error { return nil }}
	got := p.Run(ctx, cancel, Command{Argv: []string{"helper"}, StreamBytes: 3})
	if !got.Overflow || ctx.Err() != context.Canceled || string(got.Stdout) != "abc" || string(got.Stderr) != "xyz" {
		t.Fatalf("%+v", got)
	}
}

type overflowProcess struct{ core.Processes }

func (overflowProcess) Run(cmd *exec.Cmd) error {
	fmt.Fprint(cmd.Stdout, "abcd")
	fmt.Fprint(cmd.Stderr, "xyz")
	return context.Canceled
}
