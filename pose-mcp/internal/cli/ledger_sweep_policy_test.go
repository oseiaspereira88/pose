package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Spec pose-review-scope-reads-its-own-transcripts (batch review F2): the
// ledger's transcript integrity is checked even when the review policy is
// disabled, so a rewritten witnessed transcript still fails the gate.
func TestLedgerSweepRunsWithoutTheReviewPolicy(t *testing.T) {
	t.Parallel()
	root := groupInstance(t)
	writeDelegation(t, root, delegationPolicy(roundsAgent("rounder", "other", false)))
	run := ordinaryRun(t, root, "spec:alpha")
	policyPath := filepath.Join(root, ".pose", "policy", "review.json")
	raw, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	var policy map[string]any
	if err := json.Unmarshal(raw, &policy); err != nil {
		t.Fatal(err)
	}
	policy["enabled"] = false
	raw, _ = json.Marshal(policy)
	if err := os.WriteFile(policyPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(run.TranscriptPath)), []byte("rewritten"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	checker := &nativeChecker{root: root, mode: "strict", stdout: &out, out: render(&out, &errOut)}
	checker.checkReviewCloseout()
	if !strings.Contains(out.String()+errOut.String(), "review run ledger:") || !strings.Contains(out.String()+errOut.String(), run.RunID) {
		t.Fatalf("a rewritten transcript passed with the review policy disabled:\n%s%s", out.String(), errOut.String())
	}
}

// Batch review round 3, F1: an invalid review policy is reported together
// with the ledger's transcript findings, not instead of them.
func TestLedgerSweepRunsBesideAnInvalidPolicy(t *testing.T) {
	t.Parallel()
	root := groupInstance(t)
	writeDelegation(t, root, delegationPolicy(roundsAgent("rounder", "other", false)))
	run := ordinaryRun(t, root, "spec:alpha")
	if err := os.WriteFile(filepath.Join(root, ".pose", "policy", "review.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(run.TranscriptPath)), []byte("rewritten"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	checker := &nativeChecker{root: root, mode: "strict", stdout: &out, out: render(&out, &errOut)}
	checker.checkReviewCloseout()
	text := out.String() + errOut.String()
	if !strings.Contains(text, "invalid review policy") || !strings.Contains(text, run.RunID) {
		t.Fatalf("the policy error hid the ledger findings:\n%s", text)
	}
}

// Batch review round 6, check-sweep-omits-runs-with-lost-witnesses: a run
// whose witness is gone is found from its record, with its transcript.
func TestLedgerSweepFindsARunWhoseWitnessIsGone(t *testing.T) {
	t.Parallel()
	root := groupInstance(t)
	writeDelegation(t, root, delegationPolicy(roundsAgent("rounder", "other", false)))
	run := ordinaryRun(t, root, "spec:alpha")
	witness := filepath.Join(root, ".pose", "review-run-ledger", run.RunID+".json")
	if err := os.Remove(witness); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(root, filepath.FromSlash(run.TranscriptPath)), []byte("rewritten"), 0o644)
	var out, errOut bytes.Buffer
	checker := &nativeChecker{root: root, mode: "strict", stdout: &out, out: render(&out, &errOut)}
	checker.checkReviewCloseout()
	text := out.String() + errOut.String()
	if !strings.Contains(text, "missing run witness "+run.RunID) {
		t.Fatalf("a run whose witness is gone was not reported:\n%s", text)
	}
	// Its rewritten transcript is found too, not only the lost witness
	// (batch review round 8, N9).
	if !strings.Contains(text, run.RunID+": the transcript of the run is not the one its digest names") {
		t.Fatalf("the rewritten transcript of a run without a witness was not reported:\n%s", text)
	}
}

// Batch review round 9, present-invalid-witness-skips-transcript: a run whose
// witness is present but corrupted still has its transcript checked once.
func TestLedgerSweepChecksARunWhoseWitnessIsCorrupted(t *testing.T) {
	t.Parallel()
	root := groupInstance(t)
	writeDelegation(t, root, delegationPolicy(roundsAgent("rounder", "other", false)))
	run := ordinaryRun(t, root, "spec:alpha")
	witness := filepath.Join(root, ".pose", "review-run-ledger", run.RunID+".json")
	if err := os.WriteFile(witness, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(root, filepath.FromSlash(run.TranscriptPath)), []byte("rewritten"), 0o644)
	var out, errOut bytes.Buffer
	checker := &nativeChecker{root: root, mode: "strict", stdout: &out, out: render(&out, &errOut)}
	checker.checkReviewCloseout()
	text := out.String() + errOut.String()
	if !strings.Contains(text, run.RunID+": the transcript of the run is not the one its digest names") {
		t.Fatalf("the transcript of a run with a corrupted witness was not checked:\n%s", text)
	}
}
