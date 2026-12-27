package cli

import (
	"bytes"
	"io"
	"sync/atomic"
	"testing"
)

type checkAnswer struct {
	out, err string
	code     int
}

func checkInvocation(run func([]string, io.Writer, io.Writer) int, args ...string) checkAnswer {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return checkAnswer{out.String(), errb.String(), code}
}

func countHostedChecks(t *testing.T) *atomic.Int64 {
	t.Helper()
	var calls atomic.Int64
	original := runtimeHostedRun.Load()
	run := hostedRunFunc(func(args []string, out, errb io.Writer, hits *atomic.Int64) int {
		calls.Add(1)
		return (*original)(args, out, errb, hits)
	})
	runtimeHostedRun.Store(&run)
	t.Cleanup(func() { runtimeHostedRun.Store(original) })
	return &calls
}

func TestAutomaticRoutingPreservesCheckResults(t *testing.T) {
	f := newRuntimeFixture(t)
	t.Chdir(f.root)
	calls := countHostedChecks(t)
	f.start(t)
	for cmd := range hostedCommands {
		for _, args := range [][]string{{cmd, "--help"}, {cmd, "--unknown-option"}} {
			want := checkInvocation(mainCommand, args...)
			before := calls.Load()
			got := checkInvocation(Main, args...)
			if got != want || calls.Load() != before+1 {
				t.Fatalf("%v: got %+v want %+v calls %d", args, got, want, calls.Load()-before)
			}
		}
	}
	before := calls.Load()
	t.Setenv("POSE_ENV_MISMATCH", "different")
	if got, want := checkInvocation(Main, "review-check"), checkInvocation(mainCommand, "review-check"); got != want || calls.Load() != before {
		t.Fatalf("environment mismatch: %+v want %+v", got, want)
	}
}
