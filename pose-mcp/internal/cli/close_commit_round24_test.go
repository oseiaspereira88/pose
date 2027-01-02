package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 24 of pose-close-orders-the-batch-records. N505: a stale plan
// digest refuses before the records commit, so it changes no history. N504:
// a standalone close that transitioned and whose commit failed is committed
// by the next --commit call.
func TestAStaleDigestCommitsNoRecordsAndAFailedCloseCommitIsCompleted(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	withCommitIdentity(t, root)
	record := filepath.Join(root, ".pose/review-run-proofs/rrn-0123456789abcdef/rrp-abababababababababababababababababababababababababababababababab.json")
	if err := os.MkdirAll(filepath.Dir(record), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, []byte(`{"proof_id":"proof"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := gitLogLine(t, root, "HEAD", "%H")
	code, out := runPose(t, root, "close", "spec:bundle", "--apply", "--digest", "sha256:"+strings.Repeat("0", 64), "--reviewer", "agent:closeout-reviewer", "--commit-records", "batch", "--commit")
	if code == 0 || !strings.Contains(out, "changed since the plan") || gitLogLine(t, root, "HEAD", "%H") != before {
		t.Fatalf("N505: a stale digest committed the records or did not refuse: %d %s", code, out)
	}
	hook := filepath.Join(root, ".git", "hooks", "commit-msg")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ngrep -q 'chore(pose): close' \"$1\" && exit 1\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, out = runPose(t, root, "close", "spec:bundle", "--apply", "--reviewer", "agent:closeout-reviewer", "--commit-records", "batch", "--commit")
	if code == 0 || !strings.Contains(out, "closeout_plan.commit=not committed") {
		t.Fatalf("the fixture's close commit was not refused: %d %s", code, out)
	}
	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	code, out = runPose(t, root, "close", "spec:bundle", "--apply", "--commit")
	if code != 0 || !strings.Contains(out, "under POSE-Spec: bundle") {
		t.Fatalf("N504: the next --commit did not commit the transition: %d %s", code, out)
	}
	if body := gitLogLine(t, root, "HEAD", "%s%n%b"); !strings.Contains(body, "chore(pose): close bundle") {
		t.Fatalf("N504: HEAD is %q", body)
	}
}
