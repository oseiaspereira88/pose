package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// Batch round 27, G44CancelDisplay: a dispatch a signal stopped before it
// produced a run says so, with the exit of an interruption.
func TestACancelledDispatchShowsTheInterruption(t *testing.T) {
	root := groupInstance(t)
	writeDelegation(t, root, delegationPolicy(roundsAgent("rounder", "other", false)))
	f, bad := parseDelegateFlags([]string{"--agent", "rounder", "--reason", "cancelled", "spec:alpha"}, "--reason")
	if bad != "" {
		t.Fatal(bad)
	}
	// The signal arrives after the checks that precede the dispatch, while
	// the dispatch prepares its run.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	delegateBeforeDispatch = cancel
	defer func() { delegateBeforeDispatch = nil }()
	var stdout, stderr bytes.Buffer
	code := delegatePurposeOne(ctx, root, "review", nil, f, "spec:alpha", nil, "", nil, &stdout, &stderr)
	if code != 130 || !strings.Contains(stderr.String()+stdout.String(), "interrupted before the run started") {
		t.Fatalf("G44CancelDisplay: exit %d: %s%s", code, stdout.String(), stderr.String())
	}
}

// Batch round 28, G45-CancelJSON: under --json the same cancellation writes
// a document that says it was interrupted, not an empty run.
func TestACancelledDispatchShowsTheInterruptionInJSON(t *testing.T) {
	root := groupInstance(t)
	writeDelegation(t, root, delegationPolicy(roundsAgent("rounder", "other", false)))
	f, bad := parseDelegateFlags([]string{"--agent", "rounder", "--reason", "cancelled", "--json", "spec:alpha"}, "--reason")
	if bad != "" {
		t.Fatal(bad)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	delegateBeforeDispatch = cancel
	defer func() { delegateBeforeDispatch = nil }()
	var stdout, stderr bytes.Buffer
	code := delegatePurposeOne(ctx, root, "review", nil, f, "spec:alpha", nil, "", nil, &stdout, &stderr)
	var doc struct {
		Status       string         `json:"status"`
		Interruption map[string]any `json:"interruption"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil || code != 130 || doc.Status != "interrupted" || doc.Interruption == nil {
		t.Fatalf("G45-CancelJSON: exit %d %v: %s %s", code, err, stdout.String(), stderr.String())
	}
}
