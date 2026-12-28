package delegation

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

type Command struct {
	Argv, Env         []string
	Directory, Prompt string
	StreamBytes       int64
	Live              io.Writer
}

type TaskProcess struct {
	Processes core.Processes
	Isolate   func(*exec.Cmd)
	Terminate func(*exec.Cmd) error
}

type ProcessResult struct {
	Started               bool
	ExitCode              int
	Stdout, Stderr        []byte
	Overflow              bool
	Err, TerminationError error
}

// Run requires a validated command. The context also covers the caller's
// interruption classification, so the caller owns cancellation after Run.
func (p TaskProcess) Run(ctx context.Context, cancel context.CancelFunc, c Command) ProcessResult {
	cmd := p.Processes.NewProcessContext(ctx, c.Argv[0], c.Argv[1:]...)
	cmd.Dir, cmd.Env, cmd.Stdin = c.Directory, c.Env, strings.NewReader(c.Prompt)
	out, errs := core.NewBoundedCapture(c.StreamBytes, cancel), core.NewBoundedCapture(c.StreamBytes, cancel)
	cmd.Stdout, cmd.Stderr = out, errs
	if c.Live != nil {
		cmd.Stdout = io.MultiWriter(out, c.Live)
	}
	p.Isolate(cmd)
	cmd.WaitDelay = 5 * time.Second
	result := ProcessResult{ExitCode: -1}
	result.Err = p.Processes.Run(cmd)
	// Descendants can remain even after a successful leader or a wait delay.
	result.TerminationError = p.Terminate(cmd)
	if cmd.ProcessState != nil {
		result.Started = true
		result.ExitCode = cmd.ProcessState.ExitCode()
		if errors.Is(result.Err, exec.ErrWaitDelay) && cmd.ProcessState.Success() {
			result.Err = nil
		}
	}
	var outOverflow, errOverflow bool
	result.Stdout, outOverflow = out.Result()
	result.Stderr, errOverflow = errs.Result()
	result.Overflow = outOverflow || errOverflow
	return result
}
