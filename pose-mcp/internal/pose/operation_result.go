package pose

import (
	"context"
	"errors"
	"fmt"
)

// Execution causes of an inconclusive result.
const (
	ExecutionCauseDeadline = "deadline-exceeded"
	ExecutionCauseCanceled = "canceled"
)

// GateExecutionError is a gate subprocess that did not finish: its deadline
// passed or its caller cancelled it. It carries no verdict. PartialOutput is
// what the process wrote before it was stopped and is never complete.
type GateExecutionError struct {
	Command       string
	Cause         string
	PartialOutput string
	Cleanup       string
}

func (e *GateExecutionError) Error() string {
	return fmt.Sprintf("%s did not finish (%s): no verdict; %s", e.Command, e.Cause, e.Cleanup)
}

// executionCause classifies a finished context: the deadline and the
// cancellation are execution causes, checked before an exit status is read
// as a verdict.
func executionCause(ctx context.Context) string {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return ExecutionCauseDeadline
	case errors.Is(ctx.Err(), context.Canceled):
		return ExecutionCauseCanceled
	default:
		return ""
	}
}
