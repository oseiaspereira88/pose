package cli

import (
	"context"
	"github.com/harne8/pose-mcp/internal/worktreeruntime"
	"reflect"
	"sync/atomic"
	"testing"
)

func TestRuntimeLimitsParseAndPropagate(t *testing.T) {
	t.Parallel()
	f, why := parseRuntimeFlags([]string{"--heavy-cpu-millis", "1500", "--short-memory-mib", "96", "--cgroup-parent", t.TempDir()})
	if why != "" {
		t.Fatal(why)
	}
	next, why := parseRuntimeFlags(f.serveArgs())
	if why != "" || !reflect.DeepEqual(f, next) {
		t.Fatalf("%+v: %s", next, why)
	}
	for _, args := range [][]string{{"--heavy-cpu-millis", "9"}, {"--short-memory-mib", "0"}, {"--cgroup-parent", "."}, {"--heavy-memory-mib", "1", "--heavy-memory-mib", "2"}} {
		if _, why := parseRuntimeFlags(args); why == "" {
			t.Errorf("accepted %v", args)
		}
	}
}
func TestRuntimeLimitsFailClosedOutsideCgroup(t *testing.T) {
	t.Parallel()
	f, why := parseRuntimeFlags([]string{"--cgroup-parent", t.TempDir(), "--heavy-memory-mib", "128"})
	if why != "" {
		t.Fatal(why)
	}
	lanes := newHostedLanes(f.admission)
	handle := runtimeHostedHandler("", new(atomic.Int64), lanes)
	r, _ := handle(context.Background(), worktreeruntime.Request{Op: "run", Args: []string{"review-check", "--help"}})
	status := lanes.resources()["heavy"]
	if status.Configured["memory-mib"] != "128" || status.Effective || status.Supported || status.Detail == "" || r.Outcome != worktreeruntime.OutcomeCompleted || r.ExitCode != 1 || r.Stdout != "" {
		t.Fatalf("%+v %+v", status, r)
	}
	if r, _ := handle(context.Background(), worktreeruntime.Request{Op: "run", Args: []string{"surface-check", "--help"}}); r.ExitCode != 0 || r.Stdout == "" {
		t.Fatalf("other lane: %+v", r)
	}
}

func TestRuntimeAffinityAndIOFlags(t *testing.T) {
	t.Parallel()
	f, why := parseRuntimeFlags([]string{"--heavy-cpus", "0-2,5", "--short-io-max", "8:0 rbps=10000 wiops=40"})
	next, again := parseRuntimeFlags(f.serveArgs())
	if why != "" || again != "" || !reflect.DeepEqual(f, next) {
		t.Fatalf("%s %s %+v", why, again, next)
	}
	for _, arg := range []string{"", "0,1", "1-0", "-2", "2,2", "2-5,3", "01", "99999999"} {
		if validCPUList(arg) {
			t.Errorf("accepted cpus %q", arg)
		}
	}
	for _, arg := range []string{"1:0", "8:x wbps=1", "8:1 rbps=0", "8:1 rbps=1 rbps=2", "8:1 xx=1", "8:1 rbps=1\n8:2 rbps=1"} {
		if validIOMax(arg) {
			t.Errorf("accepted io %q", arg)
		}
	}
}
