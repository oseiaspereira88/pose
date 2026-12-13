package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Batch round 34, operator Output7: a failed build or validation step's
// diagnostics lose URL credentials and terminal controls before they show.
func TestAFailedPublishStepHidesURLCredentials(t *testing.T) {
	got := publishFailureText("validate", 1, "ok\nfatal: https://user:s3cret@example.invalid/x.git\x1b[2J\n")
	if strings.Contains(got, "s3cret") || strings.ContainsRune(got, '\x1b') || !strings.Contains(got, "https://***@example.invalid") {
		t.Fatalf("Output7: the step diagnostic is not sanitized: %q", got)
	}
}

// Batch round 34, operator Hook7: what a rejecting hook prints loses URL
// credentials before a triage or close reports it.
func TestARejectingHookHidesURLCredentials(t *testing.T) {
	out, err := closeGitOutput(exec.Command("sh", "-c", `printf 'rejected: https://user:s3cret@example.invalid/x.git\033[2J\n'; exit 1`))
	if err == nil {
		t.Fatal("the failure was lost")
	}
	if strings.Contains(out, "s3cret") || strings.ContainsRune(out, '\x1b') {
		t.Fatalf("Hook7: the hook output is not sanitized: %q", out)
	}
}

// Batch round 34, operator Ignored7: a triage record Git ignores, present
// before the triage writes, is refused rather than overwritten and removed.
func TestAnIgnoredTriageRecordIsRefused(t *testing.T) {
	root := newGitRepo(t)
	writeCloseoutCLIFile(t, root, ".gitignore", "records/\n")
	groupGit(t, root, "add", ".gitignore")
	groupGit(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "base")
	if err := triageRecordClean(root, "records/a.json"); err != nil {
		t.Fatalf("fixture: an absent record is refused: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "records"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeCloseoutCLIFile(t, root, "records/a.json", "{}\n")
	if err := triageRecordClean(root, "records/a.json"); err == nil {
		t.Fatal("Ignored7: an existing ignored record was accepted")
	}
}

// Batch round 34, operator Authority7 and Revision7: only the committed
// triage record is adopted, and its decision replaces an older one this
// copy of the batch holds.
func TestOnlyTheCommittedTriageIsAdoptedAndItIsAuthoritative(t *testing.T) {
	wt := newGitRepo(t)
	rel := triageRecordRel(wt, "s", "rrn-1")
	path := filepath.Join(wt, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	record := func(disposition, reason string) {
		raw := `{"schema":"` + reviewTriageSchema + `","batch":"b1","scope":"spec:s","run":"rrn-1","follow_ups":[{"id":"F1","disposition":"` + disposition + `","reason":"` + reason + `"}]}`
		if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func() {
		groupGit(t, wt, "add", "-f", rel)
		groupGit(t, wt, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "record")
	}
	record(triageWait, "written, never committed")
	s := &reviewBatchScope{Slug: "s", Run: "rrn-1", Triage: []batchFollowUp{{ID: "F1"}}}
	adoptCommittedTriage(wt, "b1", s)
	if s.Triage[0].Disposition != "" {
		t.Fatalf("Authority7: an uncommitted record was adopted: %+v", s.Triage[0])
	}
	commit()
	record(triageFix, "the newer committed reason")
	commit()
	s = &reviewBatchScope{Slug: "s", Run: "rrn-1", Triage: []batchFollowUp{{ID: "F1", Disposition: triageWait, Reason: "the older saved reason"}}}
	adoptCommittedTriage(wt, "b1", s)
	if s.Triage[0].Disposition != triageFix || s.Triage[0].Reason != "the newer committed reason" {
		t.Fatalf("Revision7: the committed decision did not replace the older one: %+v", s.Triage[0])
	}
}
