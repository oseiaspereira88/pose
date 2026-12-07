package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func withCommitIdentity(t *testing.T, root string) {
	t.Helper()
	for _, kv := range [][2]string{{"user.name", "Closer"}, {"user.email", "closer@example.invalid"}} {
		if out, err := exec.Command("git", "-C", root, "config", kv[0], kv[1]).CombinedOutput(); err != nil {
			t.Fatalf("git config: %v %s", err, out)
		}
	}
}

func gitLogLine(t *testing.T, root, rev, format string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", root, "log", "-1", "--format="+format, rev).Output()
	if err != nil {
		t.Fatalf("git log %s: %v", rev, err)
	}
	return strings.TrimSpace(string(out))
}

// Spec pose-close-orders-the-batch-records: uncommitted review records are
// named with the command that commits them (R1); --commit-records commits
// only them, under the batch's trailer (R2); --commit commits the close under
// the spec's own trailer once the spec transitioned (R3).
func TestCloseCommitsTheReviewRecordsThenTheCloseout(t *testing.T) {
	root := reviewBundleCLIFixture(t)
	withCommitIdentity(t, root)
	record := filepath.Join(root, ".pose/review-run-proofs/rrn-0123456789abcdef/witness.txt")
	if err := os.MkdirAll(filepath.Dir(record), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, []byte("proof\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := runPose(t, root, "close", "spec:bundle", "--apply", "--reviewer", "agent:closeout-reviewer")
	if code == 0 || !strings.Contains(out, "--commit-records <batch spec slug>") {
		t.Fatalf("R1: the refusal does not name the records command: %d %s", code, out)
	}
	other := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(other, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := gitLogLine(t, root, "HEAD", "%H")
	code, out = runPose(t, root, "close", "spec:bundle", "--apply", "--reviewer", "agent:closeout-reviewer", "--commit-records", "batch", "--commit")
	if code == 0 || !strings.Contains(out, "notes.txt") || gitLogLine(t, root, "HEAD", "%H") != before {
		t.Fatalf("R2: another change did not refuse the records commit: %d %s", code, out)
	}
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	code, out = runPose(t, root, "close", "spec:bundle", "--apply", "--reviewer", "agent:closeout-reviewer", "--commit-records", "batch", "--commit")
	if code != 0 || !strings.Contains(out, "closeout_plan.result=closed spec:bundle") || !strings.Contains(out, "closeout_plan.commit=") {
		t.Fatalf("close: %d %s", code, out)
	}
	if body := gitLogLine(t, root, "HEAD~1", "%s%n%b"); !strings.Contains(body, "record the review of spec:bundle") || !strings.Contains(body, "POSE-Spec: batch") {
		t.Fatalf("R2: the records commit is %q", body)
	}
	if files := gitLogLine(t, root, "HEAD~1", "%H"); files != "" {
		changed, _ := exec.Command("git", "-C", root, "show", "--name-only", "--format=", files).Output()
		if strings.TrimSpace(string(changed)) != ".pose/review-run-proofs/rrn-0123456789abcdef/witness.txt" {
			t.Fatalf("R2: the records commit holds more than the records: %s", changed)
		}
	}
	if body := gitLogLine(t, root, "HEAD", "%s%n%b"); !strings.Contains(body, "chore(pose): close bundle") || !strings.Contains(body, "POSE-Spec: bundle") {
		t.Fatalf("R3: the closeout commit is %q", body)
	}
	if status, _ := exec.Command("git", "-C", root, "status", "--porcelain", "--untracked-files=all").Output(); strings.TrimSpace(string(status)) != "" {
		t.Fatalf("R3: the close left uncommitted changes:\n%s", status)
	}
}

// R3: a close that does not transition commits nothing.
func TestCloseCommitsNothingWithoutATransition(t *testing.T) {
	root := reviewBundleCLIFixture(t)
	withCommitIdentity(t, root)
	before := gitLogLine(t, root, "HEAD", "%H")
	code, out := runPose(t, root, "close", "spec:bundle", "--apply", "--commit")
	if code == 0 || !strings.Contains(out, "closeout_plan.commit=nothing committed") {
		t.Fatalf("the stopped close did not say it committed nothing: %d %s", code, out)
	}
	if gitLogLine(t, root, "HEAD", "%H") != before {
		t.Fatal("a close without a transition committed")
	}
}
