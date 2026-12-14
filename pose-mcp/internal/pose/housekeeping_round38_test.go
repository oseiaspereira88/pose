package pose

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// round38DeadRuntime is a review runtime of attempt whose owner, naming
// project, ended, with a free lock, last changed age ago.
func round38DeadRuntime(t *testing.T, tmp, attempt, project string, age time.Duration) string {
	t.Helper()
	path, _ := reviewRunRuntimeDirPath(attempt)
	dir := mkLeftover(t, tmp, filepath.Base(path), 0)
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	writeOwnerFor(t, dir, func(o *StartLockOwner) { o.PID, o.ProcessStart, o.Worktree = gone.Process.Pid, "1", project })
	os.WriteFile(filepath.Join(dir, runtimeLockFile), nil, 0o600)
	then := time.Now().Add(-age)
	for _, p := range []string{filepath.Join(dir, "output.txt"), filepath.Join(dir, runtimeOwnerFile), filepath.Join(dir, runtimeLockFile), dir} {
		os.Chtimes(p, then, then)
	}
	return dir
}

// Batch round 38, reclaims W4: a review runtime with a free lock is checked
// against its own project's active runs, not only the scanning project's.
func TestAFreeLockStillAsksItsOwnProject(t *testing.T) {
	a := Store{Root: t.TempDir()}
	attempt := "rat-" + strings.Repeat("0123456789abcdef", 4)
	_, cancel := context.WithCancel(context.Background())
	stop, _, err := a.markDelegationActive(activeRun(attempt), cancel)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	tmp := t.TempDir()
	round38DeadRuntime(t, tmp, attempt, a.Root, 100*time.Hour)
	scan, err := ScanLeftoversFor(t.TempDir(), tmp, 72, time.Now())
	if err != nil || len(scan.Entries) != 1 || scan.Entries[0].Decision != LeftoverKeep {
		t.Fatalf("W4: another project collected a runtime its active marker names: %+v %v", scan.Entries, err)
	}
}

// Batch round 38, reclaims W20: a runtime whose run was interrupted
// resumably is kept within the retention though its owner ended; once the
// retention passed it goes, and a run continued, or not resumable, keeps
// nothing.
func TestAResumableRunKeepsItsRuntimeForTheRetention(t *testing.T) {
	s := Store{Root: t.TempDir()}
	a, err := s.reserveDelegatedReviewAttempt(attemptLedgerPlan(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	attempt := a.AttemptID
	run, err := s.recordReviewRun(ReviewRun{SchemaVersion: 1, AttemptID: attempt, Reason: a.Reason, Scope: "spec:alpha", BundleID: "rvb-ledger", BundleDigest: "sha256:bundle", Adapter: "fake", Vendor: "synthetic", Model: "test", StartedAt: "2026-12-14T00:00:00Z", EndedAt: "2026-12-14T00:00:01Z", Status: ReviewRunInterrupted, Interruption: &ReviewInterruption{Cause: ReviewInterruptionNoFinal, Resumable: true}, SessionDigest: "sha256:session", TreeDigest: "sha256:tree", PartialDigest: digestBytes(nil)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.finishDelegatedReviewAttempt(a, run); err != nil {
		t.Fatal(err)
	}
	if runs, lost, err := s.ReadReviewRuns(""); err != nil || len(lost) > 0 || len(runs) != 1 {
		t.Fatalf("fixture: the history is not whole: %v %v", lost, err)
	}
	tmp := t.TempDir()
	dir := round38DeadRuntime(t, tmp, attempt, s.Root, time.Hour)
	reason := ""
	judge := func() string {
		t.Helper()
		scan, err := ScanLeftoversFor(s.Root, tmp, 72, time.Now())
		if err != nil || len(scan.Entries) != 1 {
			t.Fatalf("scan: %+v %v", scan.Entries, err)
		}
		reason = scan.Entries[0].Reason
		return scan.Entries[0].Decision
	}
	if got := judge(); got != LeftoverKeep || !strings.Contains(reason, "can be resumed") {
		t.Fatalf("W20: a resumable run's runtime was %s within the retention", got)
	}
	then := time.Now().Add(-100 * time.Hour)
	for _, p := range []string{filepath.Join(dir, "output.txt"), filepath.Join(dir, runtimeOwnerFile), filepath.Join(dir, runtimeLockFile), dir} {
		os.Chtimes(p, then, then)
	}
	if got := judge(); got != LeftoverCollect {
		t.Fatalf("W20: a resumable run's runtime was %s after the retention", got)
	}
	path, _ := reviewRunRuntimeDirPath(attempt)
	runs := []ReviewRun{
		{RunID: run.RunID, AttemptID: attempt, Status: ReviewRunInterrupted, Interruption: &ReviewInterruption{Resumable: true}},
		{RunID: "rrn-other", AttemptID: "rat-" + strings.Repeat("2", 64), Status: ReviewRunInterrupted, Interruption: &ReviewInterruption{Resumable: false}},
	}
	if got := resumableRunOf(runs, filepath.Base(path)); got != run.RunID {
		t.Fatalf("W20: the interrupted run was not found resumable: %q", got)
	}
	runs = append(runs, ReviewRun{RunID: "rrn-next", Resumes: run.RunID})
	if got := resumableRunOf(runs, filepath.Base(path)); got != "" {
		t.Fatalf("W20: a continued run was still resumable: %q", got)
	}
	other, _ := reviewRunRuntimeDirPath("rat-" + strings.Repeat("2", 64))
	if got := resumableRunOf(runs, filepath.Base(other)); got != "" {
		t.Fatalf("W20: a run interrupted without a resume was resumable: %q", got)
	}
}

// Batch round 39, reclaims Z3: a continued round runs in its predecessor's
// runtime, which its safety record names; that runtime is its, not the one
// its own attempt would name.
func TestAContinuedRoundKeepsThePredecessorsRuntime(t *testing.T) {
	predecessor, _ := reviewRunRuntimeDirPath("rat-" + strings.Repeat("3", 64))
	own, _ := reviewRunRuntimeDirPath("rat-" + strings.Repeat("4", 64))
	runs := []ReviewRun{{RunID: "rrn-round", AttemptID: "rat-" + strings.Repeat("4", 64), Status: ReviewRunInterrupted, Interruption: &ReviewInterruption{Resumable: true}, Safety: &ReviewExecutionSafety{RuntimeID: filepath.Base(predecessor)}}}
	if got := resumableRunOf(runs, filepath.Base(predecessor)); got != "rrn-round" {
		t.Fatalf("Z3: the runtime a continued round ran in was not found resumable: %q", got)
	}
	if got := resumableRunOf(runs, filepath.Base(own)); got != "" {
		t.Fatalf("Z3: the runtime its own attempt would name was taken for its: %q", got)
	}
}
