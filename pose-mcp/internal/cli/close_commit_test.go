package cli

import "github.com/harne8/pose-mcp/internal/core"

import (
	posemodel "github.com/harne8/pose-mcp/internal/pose"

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
	// Batch round 14, close-orders F10: the refusal still names the records
	// and the command, after what to do first.
	if code, out := runPose(t, root, "close", "spec:bundle", "--apply", "--reviewer", "agent:closeout-reviewer"); code == 0 || !strings.Contains(out, "1 review record(s) and other changes (notes.txt)") {
		t.Fatalf("F10: the records are not named beside the other change: %d %s", code, out)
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
		if strings.TrimSpace(string(changed)) != ".pose/review-run-proofs/rrn-0123456789abcdef/rrp-abababababababababababababababababababababababababababababababab.json" {
			t.Fatalf("R2: the records commit holds more than the records: %s", changed)
		}
	}
	if body := gitLogLine(t, root, "HEAD", "%s%n%b"); !strings.Contains(body, "chore(pose): close bundle") || !strings.Contains(body, "POSE-Spec: bundle") {
		t.Fatalf("R3: the closeout commit is %q", body)
	}
	// The spec's changelog fragment, which the close owes, is in the close's
	// commit (spec pose-check-warnings-are-real R1).
	if head, _ := exec.Command("git", "-C", root, "show", "--name-only", "--format=", "HEAD").Output(); !strings.Contains(string(head), ".pose/changelogs/unreleased/bundle.md") {
		t.Fatalf("R1: the close's commit lacks the spec's fragment: %s", head)
	}
	// Only the transfer lock is left: dirty before the close and unchanged by
	// it, so not the closeout's (real instances ignore it).
	if status, _ := exec.Command("git", "-C", root, "status", "--porcelain", "--untracked-files=all").Output(); strings.TrimSpace(string(status)) != "?? .pose/transfers/.authority-transfer.lock" {
		head, _ := exec.Command("git", "-C", root, "show", "--name-only", "--format=", "HEAD").Output()
		t.Fatalf("R3: the close left uncommitted changes:\n%s\nHEAD: %s", status, head)
	}
}

// R3: a close that does not transition commits nothing.
func TestCloseCommitsNothingWithoutATransition(t *testing.T) {
	t.Parallel()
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

// Batch round 14, F03: the close commits what it changed, not what was
// already dirty.
func TestTheCloseCommitsOnlyWhatItChanged(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	writeCloseoutCLIFile(t, root, ".pose/results/before.json", "{}")
	before := dirtyContents(root)
	if len(before) != 1 {
		t.Fatalf("before: %v", before)
	}
	writeCloseoutCLIFile(t, root, ".pose/specs/closed.md", "closed\n")
	result := posemodel.OperationResult{Outcome: posemodel.OutcomeCompleted, Effects: []posemodel.OperationEffect{{Effect: "spec-closed"}}}
	note := commitCloseout(root, "spec:alpha", before, false, &result)
	if !strings.Contains(note, "left uncommitted, dirty before the close: .pose/results/before.json") {
		t.Fatalf("the note does not name what was left: %s", note)
	}
	if files := groupGit(t, root, "show", "--name-only", "--format=", "HEAD"); files != ".pose/specs/closed.md" {
		t.Fatalf("the close commit holds %q", files)
	}
}

// Batch round 14, close F06: the records' trailer is a slug, never the
// closed spec's own.
func TestTheRecordsTrailerIsNotTheClosedSpec(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	for _, slug := range []string{"bundle", "Bad Slug"} {
		code, out := runPose(t, root, "close", "spec:bundle", "--apply", "--commit-records", slug)
		if code == 0 || !strings.Contains(out, "--commit-records") {
			t.Fatalf("%q was accepted as the records' trailer: %d %s", slug, code, out)
		}
	}
}

// Batch round 14, close-orders F04 and F07: a close that took effect and
// could not be committed fails the call, and under --json the result says
// what --commit did.
func TestAFailedCloseoutCommitFailsTheCall(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	withCommitIdentity(t, root)
	code, out, _ := runPoseSplit(t, root, "close", "spec:bundle", "--apply", "--commit", "--json")
	if code == 0 || !strings.Contains(out, `"commit": "nothing committed`) {
		t.Fatalf("F07: the JSON result of a stopped close omits what --commit did: %d %s", code, out)
	}
	hook := filepath.Join(root, ".git", "hooks", "commit-msg")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ngrep -q 'chore(pose): close' \"$1\" && { echo 'closeouts are refused here' >&2; exit 1; }\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, out = runPose(t, root, "close", "spec:bundle", "--apply", "--reviewer", "agent:closeout-reviewer", "--commit")
	if !strings.Contains(out, "closeout_plan.result=closed spec:bundle") || !strings.Contains(out, "closeout_plan.commit=not committed") {
		t.Fatalf("the fixture did not reach a failed closeout commit: %d %s", code, out)
	}
	if code == 0 {
		t.Fatalf("F04: a closeout that was not committed exited 0: %s", out)
	}
}

// Batch round 14, close-orders F09: deleting or editing a record already in
// history is not a review record to commit.
func TestARecordInHistoryIsNotCommittedAsANewOne(t *testing.T) {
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
	if out, err := exec.Command("git", "-C", root, "add", "-A").CombinedOutput(); err != nil {
		t.Fatalf("git add: %v %s", err, out)
	}
	if out, err := exec.Command("git", "-C", root, "commit", "-qm", "a record in history").CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v %s", err, out)
	}
	before := gitLogLine(t, root, "HEAD", "%H")
	for _, change := range []func() error{
		func() error { return os.WriteFile(record, []byte("rewritten\n"), 0o644) },
		func() error { return os.Remove(record) },
	} {
		if err := change(); err != nil {
			t.Fatal(err)
		}
		code, out := runPose(t, root, "close", "spec:bundle", "--apply", "--reviewer", "agent:closeout-reviewer", "--commit-records", "batch")
		if code == 0 || gitLogLine(t, root, "HEAD", "%H") != before || !strings.Contains(out, "rrp-abababababababababababababababababababababababababababababababab.json") {
			t.Fatalf("a change to a record in history was committed as a record: %d %s", code, out)
		}
		if err := os.WriteFile(record, []byte(`{"proof_id":"proof"}`+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Batch round 27, N804: a new bundle, exempt from what keeps the close
// as the close's own output, is still a record --commit-records publishes.
func TestTheRecordsCommitTakesTheExemptRecords(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	withCommitIdentity(t, root)
	for _, name := range []string{".pose/review-run-proofs/rrn-0123456789abcdef/rrp-abababababababababababababababababababababababababababababababab.json", ".pose/review-bundles/rvb-0123456789abcdef.json"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		content := `{"proof_id":"proof"}` + "\n"
		if strings.Contains(name, "rvb-") {
			content = `{"bundle_id":"rvb-0123456789abcdef"}` + "\n"
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, out := runPose(t, root, "close", "spec:bundle", "--apply", "--reviewer", "agent:closeout-reviewer", "--commit-records", "batch")
	if !strings.Contains(out, "2 review record(s)") {
		t.Fatalf("N804: the records commit did not take the exempt bundle: %s", out)
	}
	changed, _ := exec.Command("git", "-C", root, "show", "--name-only", "--format=", "HEAD").Output()
	if !strings.Contains(string(changed), "rvb-0123456789abcdef.json") {
		t.Fatalf("N804: the records commit holds %s", changed)
	}
}

// Batch round 28, N701 and Close9CrashOwnership (replacing round 27 N802):
// a --commit close stopped after the spec transitioned, before it recorded
// its outputs, cannot tell what it wrote from edits made since in the same
// directories. The next --commit adopts nothing under the spec's trailer: it
// stops, names what is left and retires the marker for explicit recovery.
func TestAStoppedTransitionStopsForExplicitRecovery(t *testing.T) {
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
	head := gitLogLine(t, root, "HEAD", "%H")
	if err := saveCloseCommitMarker(root, closeCommitMarker{Ref: "spec:bundle", DirtyBefore: map[string]string{}, Head: head}); err != nil {
		t.Fatal(err)
	}
	// The transition happens without the marker hearing of it.
	if code, out := runPose(t, root, "close", "spec:bundle", "--apply", "--reviewer", "agent:closeout-reviewer", "--commit-records", "batch"); code != 0 || !strings.Contains(out, "closeout_plan.result=closed") {
		t.Fatalf("close: %d %s", code, out)
	}
	if !closeTransitionUnpublished(root, "spec:bundle") {
		t.Fatal("the fixture's transition is not pending")
	}
	afterRecords := gitLogLine(t, root, "HEAD", "%H")
	if err := saveCloseCommitMarker(root, closeCommitMarker{Ref: "spec:bundle", DirtyBefore: map[string]string{}, Head: afterRecords}); err != nil {
		t.Fatal(err)
	}
	// An edit made since, in a close-output directory.
	unrelated := filepath.Join(root, ".pose/reports/unrelated-edit.md")
	if err := os.MkdirAll(filepath.Dir(unrelated), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unrelated, []byte("someone else's\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := runPose(t, root, "close", "spec:bundle", "--apply", "--commit")
	if code == 0 || !strings.Contains(out, "without recording its outputs") || !strings.Contains(out, "unrelated-edit.md") {
		t.Fatalf("N701: the stopped transition was not stopped for recovery: %d %s", code, out)
	}
	if gitLogLine(t, root, "HEAD", "%H") != afterRecords {
		t.Fatal("N701: a commit adopted the stopped close's directories")
	}
	if _, ok, _ := loadCloseCommitMarker(root, "spec:bundle"); ok {
		t.Fatal("N701: the marker outlived the stop")
	}
}

// Batch round 28, Close9MarkerFailure: a marker that cannot be read is not
// an absent one, and a --commit close that cannot establish its recovery
// stops before the transition.
func TestAnUnreadableMarkerStopsTheCloseBeforeTheTransition(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	withCommitIdentity(t, root)
	path, err := closeCommitMarkerPath(root, "spec:bundle")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{torn"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := runPose(t, root, "close", "spec:bundle", "--apply", "--reviewer", "agent:closeout-reviewer", "--commit")
	if code == 0 || !strings.Contains(out, "cannot be read") {
		t.Fatalf("Close9MarkerFailure: an unreadable marker did not stop the close: %d %s", code, out)
	}
	if closeTransitionUnpublished(root, "spec:bundle") {
		t.Fatal("Close9MarkerFailure: the spec transitioned without a recoverable marker")
	}
}

// Batch round 28, Close9PartialPublication: a --commit that could not
// commit the spec's transition, here because the spec was dirty with that
// content before the close, does not report the close as committed.
func TestACommitWithoutTheTransitionIsNotAPublication(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	withCommitIdentity(t, root)
	rel := ".pose/specs/bundle/spec.md"
	raw, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	done := strings.Replace(string(raw), "status: in-progress", "status: done", 1)
	if done == string(raw) {
		t.Fatal("the fixture's spec has no in-progress status")
	}
	if err := os.WriteFile(filepath.Join(root, rel), []byte(done), 0o644); err != nil {
		t.Fatal(err)
	}
	if !closeTransitionUnpublished(root, "spec:bundle") {
		t.Fatal("the fixture's transition is not pending")
	}
	before := map[string]string{rel: closeoutFileDigest(root, rel)}
	result := core.NewOperationResult("close.apply", "spec:bundle")
	result.Outcome = posemodel.OutcomeAlreadySatisfied
	note := commitCloseout(root, "spec:bundle", before, true, &result)
	if !strings.HasPrefix(note, "not committed") {
		t.Fatalf("Close9PartialPublication: an unpublished transition was reported as %q", note)
	}
	for _, e := range result.Effects {
		if e.Effect == "closeout-committed" {
			t.Fatal("Close9PartialPublication: closeout-committed without the transition")
		}
	}
}

// Batch round 28, Close9ResumeHead: a resumed close whose --commit-records
// commits the records first keeps the marker an earlier invocation bound to
// the head before that commit, with the outputs it recorded.
func TestTheRecordsCommitCarriesTheCloseMarker(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	withCommitIdentity(t, root)
	record := filepath.Join(root, ".pose/review-run-proofs/rrn-0123456789abcdef/rrp-"+strings.Repeat("ab", 32)+".json")
	if err := os.MkdirAll(filepath.Dir(record), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, []byte(`{"proof_id":"proof"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	head := gitLogLine(t, root, "HEAD", "%H")
	earlier := ".pose/results/earlier-step.json"
	if err := saveCloseCommitMarker(root, closeCommitMarker{Ref: "spec:bundle", DirtyBefore: map[string]string{}, Head: head, Outputs: map[string]string{earlier: "sha256:00"}}); err != nil {
		t.Fatal(err)
	}
	// No reviewer: the close commits the records, then stops resumably
	// before its mechanical attestation.
	code, out := runPose(t, root, "close", "spec:bundle", "--apply", "--commit-records", "batch", "--commit")
	after := gitLogLine(t, root, "HEAD", "%H")
	if after == head {
		t.Fatalf("the records were not committed: %d %s", code, out)
	}
	m, ok, err := loadCloseCommitMarker(root, "spec:bundle")
	if err != nil || !ok {
		t.Fatalf("the stopped close kept no marker: %v %s", err, out)
	}
	if m.Head != after || m.Outputs[earlier] != "sha256:00" {
		t.Fatalf("Close9ResumeHead: the marker did not follow the records commit: head %s (want %s), outputs %v", m.Head, after, m.Outputs)
	}
}

// Batch round 28, Close9OtherDirty: a flat index edited before the close,
// which the engine's blocking list leaves out as a close output, still
// keeps the records commit when this close did not produce it.
func TestAnUnownedEvidenceOutputKeepsTheRecordsCommit(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	withCommitIdentity(t, root)
	record := filepath.Join(root, ".pose/review-run-proofs/rrn-0123456789abcdef/rrp-"+strings.Repeat("ab", 32)+".json")
	if err := os.MkdirAll(filepath.Dir(record), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, []byte(`{"proof_id":"proof"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeCloseoutCLIFile(t, root, ".pose/indexes/releases.json", "{\"hand\":\"edited\"}\n")
	head := gitLogLine(t, root, "HEAD", "%H")
	code, out := runPose(t, root, "close", "spec:bundle", "--apply", "--reviewer", "agent:closeout-reviewer", "--commit-records", "batch")
	if code == 0 || !strings.Contains(out, "releases.json") || gitLogLine(t, root, "HEAD", "%H") != head {
		t.Fatalf("Close9OtherDirty: an unowned evidence output did not keep the records commit: %d %s", code, out)
	}
}

// Batch round 29, Outcome: a close whose owed commit fails reports a failed
// outcome in its result, not completed.
func TestAFailedCloseCommitFailsTheOutcome(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	before := dirtyContents(root)
	writeCloseoutCLIFile(t, root, ".pose/specs/closed.md", "closed\n")
	gitDir := strings.TrimSpace(groupGit(t, root, "rev-parse", "--absolute-git-dir"))
	if err := os.WriteFile(filepath.Join(gitDir, "index.lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	result := posemodel.OperationResult{Outcome: posemodel.OutcomeCompleted, Effects: []posemodel.OperationEffect{{Effect: "spec-closed"}}}
	note := commitCloseout(root, "spec:alpha", before, false, &result)
	if !strings.HasPrefix(note, "not committed") {
		t.Fatalf("the locked commit was reported as %q", note)
	}
	if result.Outcome != posemodel.OutcomeFailed {
		t.Fatalf("Outcome: a failed close commit left the outcome %q", result.Outcome)
	}
}

// Batch round 30, C11Gate: an attestation Git ignores is outside history as
// much as an untracked one; it keeps the close like any uncommitted
// approval, and is named.
func TestAnIgnoredAttestationKeepsTheClose(t *testing.T) {
	t.Parallel()
	root := reviewBundleCLIFixture(t)
	withCommitIdentity(t, root)
	rel := ".pose/review-attestations/rva-0123456789abcdef.json"
	if err := os.MkdirAll(filepath.Join(root, filepath.Dir(rel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, rel), []byte(`{"attestation_id":"rva-0123456789abcdef"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	exclude := filepath.Join(root, ".git", "info", "exclude")
	os.MkdirAll(filepath.Dir(exclude), 0o755)
	if err := os.WriteFile(exclude, []byte(rel+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if status, _ := exec.Command("git", "-C", root, "status", "--porcelain").Output(); strings.Contains(string(status), "rva-0123456789abcdef") {
		t.Fatalf("fixture: the attestation is not ignored: %s", status)
	}
	code, out := runPose(t, root, "close", "spec:bundle", "--apply", "--reviewer", "agent:closeout-reviewer")
	if code == 0 || !strings.Contains(out, "rva-0123456789abcdef") {
		t.Fatalf("C11Gate: an ignored attestation did not keep the close: %d %s", code, out)
	}
	// Batch round 31, Ignore12: the advice says the record is ignored and
	// how to resolve it, and --commit-records refuses before staging.
	// Batch round 32, Advice13: after the exclusion, the advice still names
	// the batch command to run once the records can be committed.
	if !strings.Contains(out, "ignored by Git") || !strings.Contains(out, "once Git no longer ignores them") || !strings.Contains(out, "--commit-records <batch spec slug>`") {
		t.Fatalf("Ignore12/Advice13: the ignored record's advice: %s", out)
	}
	code, out = runPose(t, root, "close", "spec:bundle", "--apply", "--reviewer", "agent:closeout-reviewer", "--commit-records", "batch")
	if code == 0 || !strings.Contains(out, "ignored by Git") {
		t.Fatalf("Ignore12: --commit-records with an ignored record: %d %s", code, out)
	}
	if staged, _ := exec.Command("git", "-C", root, "diff", "--cached", "--name-only").Output(); len(staged) != 0 {
		t.Fatalf("Ignore12: the refused call staged %s", staged)
	}
}

// Batch round 30, C11Report: when the records commit landed and the marker
// could not follow it, the result carries the commit instead of saying no
// record was committed.
func TestARecordsCommitThatLandedIsReportedWhenALaterStepFails(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root writes through a read-only directory")
	}
	root := reviewBundleCLIFixture(t)
	withCommitIdentity(t, root)
	record := filepath.Join(root, ".pose/review-run-proofs/rrn-0123456789abcdef/rrp-"+strings.Repeat("ab", 32)+".json")
	if err := os.MkdirAll(filepath.Dir(record), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, []byte(`{"proof_id":"proof"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	head := gitLogLine(t, root, "HEAD", "%H")
	if err := saveCloseCommitMarker(root, closeCommitMarker{Ref: "spec:bundle", DirtyBefore: map[string]string{}, Head: head, Outputs: map[string]string{}}); err != nil {
		t.Fatal(err)
	}
	path, err := closeCommitMarkerPath(root, "spec:bundle")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(path), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(filepath.Dir(path), 0o755) })
	code, out := runPose(t, root, "close", "spec:bundle", "--apply", "--commit-records", "batch", "--commit", "--json")
	after := gitLogLine(t, root, "HEAD", "%H")
	if after == head {
		t.Fatalf("fixture: the records were not committed: %d %s", code, out)
	}
	if code == 0 || strings.Contains(out, "records-not-committed") || !strings.Contains(out, "records-committed") || !strings.Contains(out, after) {
		t.Fatalf("C11Report: a landed records commit is not reported: %d %s", code, out)
	}
	// Batch round 31, Recovery12: the resume the result names is a command
	// the close takes, once the marker can be written again.
	if strings.Contains(out, "--apply --resume") || !strings.Contains(out, "pose close spec:bundle --resume --commit") {
		t.Fatalf("Recovery12: the resume advice: %s", out)
	}
	os.Chmod(filepath.Dir(path), 0o755)
	if code, out := runPose(t, root, "close", "spec:bundle", "--resume", "--commit", "--json"); code == 2 {
		t.Fatalf("Recovery12: the advised resume is refused as usage: %s", out)
	}
}

// Batch round 30, C11Results: with the evidence step skipped, a dirty
// results file is not claimed as the close's own output.
func TestASkippedValidationClaimsNoResults(t *testing.T) {
	t.Parallel()
	root := batchInstance(t, "")
	writeCloseoutCLIFile(t, root, ".pose/policy/delivery.json", `{"schema_version":1,"enabled":true,"results_path":".pose/results/delivery-validation.json"}`+"\n")
	groupGit(t, root, "add", ".pose/policy/delivery.json")
	groupGit(t, root, "commit", "-q", "-m", "policy")
	writeCloseoutCLIFile(t, root, ".pose/results/delivery-validation.json", "{}\n")
	store := cliGovernedStore(root)
	for _, skipped := range []bool{true, false} {
		checkpoint := posemodel.CloseoutCheckpoint{SchemaVersion: posemodel.CloseoutCheckpointSchemaVersion, Scope: "spec:alpha", StartedAt: "2026-12-12T00:00:00Z", PlanDigest: "sha256:00"}
		var result posemodel.OperationResult
		recordCloseOutputs(posemodel.Checkpoints(store), root, &checkpoint, &result, skipped)
		_, claimed := checkpoint.OutputDigests[".pose/results/delivery-validation.json"]
		if claimed == skipped {
			t.Fatalf("C11Results: evidence skipped=%v, results claimed=%v", skipped, claimed)
		}
	}
}
