package pose

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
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
	a := ProjectRead{Root: t.TempDir()}
	attempt := "rat-" + strings.Repeat("0123456789abcdef", 4)
	_, cancel := context.WithCancel(context.Background())
	stop, _, err := markDelegationActive(a.Root, activeRun(attempt), cancel)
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
	s, run := interruptedRuntimeFixture(t)
	attempt := run.AttemptID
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

// TestAResumableRuntimeKeepsItsOwnersRetention covers batch round 46,
// reclaims F9 and F16: a runtime 100 hours old whose run can be resumed is
// kept when its own project keeps runs 200 hours, though the collector's
// retention is 72; when its project's retention cannot be read it is kept;
// and an unbounded retention, the collector's own unreadable one, collects
// nothing by age.
func TestAResumableRuntimeKeepsItsOwnersRetention(t *testing.T) {
	s := ProjectRead{Root: t.TempDir()}
	a, err := reserveDelegatedReviewAttempt(s.Root, attemptLedgerFor(s).reviewAttemptAdmission, attemptLedgerPlan(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	attempt := a.AttemptID
	run, err := RunWrites(s).recordReviewRun(ReviewRun{SchemaVersion: 1, AttemptID: attempt, Reason: a.Reason, Scope: "spec:alpha", BundleID: "rvb-ledger", BundleDigest: "sha256:bundle", Adapter: "fake", Vendor: "synthetic", Model: "test", StartedAt: "2026-12-14T00:00:00Z", EndedAt: "2026-12-14T00:00:01Z", Status: ReviewRunInterrupted, Interruption: &ReviewInterruption{Cause: ReviewInterruptionNoFinal, Resumable: true}, SessionDigest: "sha256:session", TreeDigest: "sha256:tree", PartialDigest: digestBytes(nil)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := finishDelegatedReviewAttempt(s.Root, a, run); err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	dir := round38DeadRuntime(t, tmp, attempt, s.Root, time.Hour)
	then := time.Now().Add(-100 * time.Hour)
	for _, p := range []string{filepath.Join(dir, "output.txt"), filepath.Join(dir, runtimeOwnerFile), filepath.Join(dir, runtimeLockFile), dir} {
		os.Chtimes(p, then, then)
	}
	policy := filepath.Join(s.Root, ".pose", "policy", settingapi.SettingsPolicyFile)
	if err := os.MkdirAll(filepath.Dir(policy), 0o755); err != nil {
		t.Fatal(err)
	}
	judge := func(retention int) (string, string) {
		t.Helper()
		scan, err := ScanLeftoversFor(s.Root, tmp, retention, time.Now())
		if err != nil || len(scan.Entries) != 1 {
			t.Fatalf("scan: %+v %v", scan.Entries, err)
		}
		return scan.Entries[0].Decision, scan.Entries[0].Reason
	}
	os.WriteFile(policy, []byte(`{"schema_version":1,"values":{"`+settingapi.SettingHousekeepingUnownedRetentionHours+`":200}}`), 0o644)
	if got, why := judge(72); got != LeftoverKeep || !strings.Contains(why, "can be resumed") {
		t.Fatalf("F9: the owner's 200h retention did not keep its resumable runtime: %s %q", got, why)
	}
	os.WriteFile(policy, []byte(`{"schema_version":1,"values":{"`+settingapi.SettingHousekeepingUnownedRetentionHours+`":"soon"}}`), 0o644)
	if got, why := judge(72); got != LeftoverKeep || !strings.Contains(why, "retention of its project cannot be read") {
		t.Fatalf("F9: an owner with an unreadable retention lost its runtime: %s %q", got, why)
	}
	os.WriteFile(policy, []byte(`{"schema_version":1,"values":{"`+settingapi.SettingHousekeepingUnownedRetentionHours+`":1}}`), 0o644)
	if got, _ := judge(72); got != LeftoverCollect {
		t.Fatalf("fixture: past both retentions the runtime was %s", got)
	}
	if got, _ := judge(math.MaxInt); got != LeftoverKeep {
		t.Fatalf("F16: an unbounded retention collected a resumable runtime by age: %s", got)
	}
}

func interruptedRuntimeFixture(t *testing.T) (ProjectRead, ReviewRun) {
	t.Helper()
	s := ProjectRead{Root: t.TempDir()}
	a, err := reserveDelegatedReviewAttempt(s.Root, attemptLedgerFor(s).reviewAttemptAdmission, attemptLedgerPlan(), time.Now())
	if err != nil {
		t.Fatal(err)
	}

	run, err := RunWrites(s).recordReviewRun(ReviewRun{SchemaVersion: 1, AttemptID: a.AttemptID, Reason: a.Reason, Scope: "spec:alpha", BundleID: "rvb-ledger", BundleDigest: "sha256:bundle", Adapter: "fake", Vendor: "synthetic", Model: "test", StartedAt: "2026-12-14T00:00:00Z", EndedAt: "2026-12-14T00:00:01Z", Status: ReviewRunInterrupted, Interruption: &ReviewInterruption{Cause: ReviewInterruptionNoFinal, Resumable: true}, SessionDigest: "sha256:session", TreeDigest: "sha256:tree", PartialDigest: digestBytes(nil)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := finishDelegatedReviewAttempt(s.Root, a, run); err != nil {
		t.Fatal(err)
	}
	if runs, lost, err := ReviewRuns(s).ReadReviewRuns(""); err != nil || len(lost) > 0 || len(runs) != 1 {
		t.Fatalf("fixture: the history is not whole: %v %v", lost, err)
	}
	return s, run
}

func TestStorageResiduePendingContinuation(t *testing.T) {
	s, run := interruptedRuntimeFixture(t)
	tmp := t.TempDir()
	dir := round38DeadRuntime(t, tmp, run.AttemptID, s.Root, 120*time.Hour)
	scan := func() Leftover {
		result, err := ScanLeftoversFor(s.Root, tmp, 72, time.Now())
		if err != nil || len(result.Entries) != 1 {
			t.Fatal(err, result)
		}
		return result.Entries[0]
	}
	old := scan()
	if old.Decision != LeftoverCollect {
		t.Fatal(old.Reason)
	}
	if err := claimReviewContinuation(s.Root, run, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := scan(); got.Decision != LeftoverKeep {
		t.Error("pending claim ignored after retention", got.Reason)
	}
	if err := RemoveLeftover(tmp, old); err == nil {
		t.Fatal("removed runtime with a new pending claim")
	}
	if _, err := os.Stat(filepath.Join(dir, "output.txt")); err != nil {
		t.Fatal(err)
	}
}
