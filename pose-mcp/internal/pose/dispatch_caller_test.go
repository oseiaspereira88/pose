package pose

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCanceledGroupPlanning(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := DispatchPlans(Store{Root: t.TempDir()}).PlanReviewDispatchInGroupContext(ctx, "spec:a", "review", "", "fake", &ReviewGroupMember{Group: "g"})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
func TestRoutingProbeStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := runDelegationProbe(ctx, DelegationProbe{Command: []string{"sleep", "3"}, Timeout: "4s"}, nil)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 2*time.Second {
		t.Fatal(err)
	}
}
func TestGitlinkControlReadsHonorCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := gitlinkStoreControlsContext(ctx, t.TempDir()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := digestControlTree("missing", "config", nil, &gitlinkControlBudget{ctx: ctx, entries: 2}, 0); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
func TestWorktreeComparisonStopsGitAtDeadline(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte("#!/bin/sh\nexec /bin/sleep 3\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := (conversionTree{dir: dir}).matches(ctx, "file", "abc", nil)
	if err == nil || ctx.Err() == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("%v %v", err, ctx.Err())
	}
}
