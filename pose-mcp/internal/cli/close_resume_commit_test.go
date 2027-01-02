package cli

import "testing"

// A stopped close asked to commit shows a resume command that commits too
// (batch round 15, close-orders N14).
func TestAStoppedCommitCloseResumesWithCommit(t *testing.T) {
	t.Parallel()
	next := "the lifecycle is done; verify again with `pose closeout-check spec:a` or `pose close spec:a --resume`"
	got := resumeKeepsCommit(next, "spec:a")
	want := "the lifecycle is done; verify again with `pose closeout-check spec:a` or `pose close spec:a --resume --commit`"
	if got != want {
		t.Fatalf("resume command = %q, want %q", got, want)
	}
	if other := resumeKeepsCommit("`pose close spec:b --resume`", "spec:a"); other != "`pose close spec:b --resume`" {
		t.Fatalf("another scope's command changed: %q", other)
	}
}
