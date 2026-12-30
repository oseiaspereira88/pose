package pose

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	settingapi "github.com/harne8/pose-mcp/internal/settings"
)

// Batch round 19 of pose-activity-events-journal.

// J02: concurrent writers never lose a line or pass the bound, and the
// reader sees every event they wrote.
func TestConcurrentActivityWritersShareTheJournal(t *testing.T) {
	root := activityRepo(t, "Dev")
	s := ProjectRead{Root: root}
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs <- Activities(s.Root, s.Federation.ProjectID).RecordActivity(settingapi.ActivitySpecStarted, "alpha", nil, fmt.Sprint(i))
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	events, err := ReadActivity(root, ActivityFilter{})
	if err != nil || len(events) != 64 {
		t.Fatalf("J02: %d events of 64: %v", len(events), err)
	}
}

// J03: a branch that looks like an email is not recorded.
func TestABranchHoldingAnEmailIsNotRecorded(t *testing.T) {
	root := activityRepo(t, "Dev")
	if out, err := exec.Command("git", "-C", root, "checkout", "-q", "-b", "dev@example.invalid").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if err := Activities(root, "").RecordActivity(settingapi.ActivitySpecStarted, "alpha", nil, "x"); err != nil {
		t.Fatal(err)
	}
	events, _ := ReadActivity(root, ActivityFilter{})
	if len(events) != 1 || events[0].Branch != "" {
		t.Fatalf("J03: %+v", events)
	}
}

// J04, J14: a journal that is not a regular file, or one larger than any
// generation the writer keeps, is refused, by the reader and the writer.
func TestTheActivityJournalIsABoundedRegularFile(t *testing.T) {
	root := activityRepo(t, "Dev")
	dir := activityGit(root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	journal := filepath.Join(dir, activityJournalName)
	if err := os.WriteFile(journal+".target", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(journal+".target", journal); err != nil {
		t.Skip("no symlinks here")
	}
	if _, err := ReadActivity(root, ActivityFilter{}); err == nil {
		t.Fatal("J04: a linked journal was read")
	}
	if err := Activities(root, "").RecordActivity(settingapi.ActivitySpecStarted, "alpha", nil, "x"); err == nil {
		t.Fatal("J14: an append followed a link")
	}
	os.Remove(journal)
	if err := os.WriteFile(journal, []byte(strings.Repeat("{}\n", activityReadMaxBytes/3+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadActivity(root, ActivityFilter{}); err == nil {
		t.Fatal("J04: an overgrown journal was read")
	}
}

// J05: events are listed by instant, not by the text of their timestamps.
func TestActivityIsListedByInstant(t *testing.T) {
	root := activityRepo(t, "Dev")
	s := ProjectRead{Root: root}
	defer func(old func() time.Time) { activityNow = old }(activityNow)
	whole := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	activityNow = func() time.Time { return whole }
	Activities(s.Root, s.Federation.ProjectID).RecordActivity(settingapi.ActivitySpecStarted, "whole", nil, "a")
	activityNow = func() time.Time { return whole.Add(500 * time.Millisecond) }
	Activities(s.Root, s.Federation.ProjectID).RecordActivity(settingapi.ActivitySpecStarted, "later", nil, "b")
	events, _ := ReadActivity(root, ActivityFilter{})
	if len(events) != 2 || events[0].Spec != "later" {
		t.Fatalf("J05: %+v", events)
	}
}

// J06: a Git lookup that fails inside a repository is reported; outside a
// repository nothing is recorded and nothing fails.
func TestAFailedJournalLookupIsReported(t *testing.T) {
	if err := Activities(t.TempDir(), "").RecordActivity(settingapi.ActivitySpecStarted, "alpha", nil, "x"); err != nil {
		t.Fatalf("J06: outside a repository: %v", err)
	}
	root := activityRepo(t, "Dev")
	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte("[core\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Activities(root, "").RecordActivity(settingapi.ActivitySpecStarted, "alpha", nil, "x"); err == nil {
		t.Fatal("J06: a failed lookup inside a repository was silent")
	}
}

// J09: linked worktrees with different directory names record one project.
func TestLinkedWorktreesRecordOneProject(t *testing.T) {
	root := activityRepo(t, "Dev")
	linked := filepath.Join(t.TempDir(), "other-name")
	if out, err := exec.Command("git", "-C", root, "worktree", "add", "-q", "-b", "side", linked).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	Activities(root, "").RecordActivity(settingapi.ActivitySpecStarted, "alpha", nil, "a")
	Activities(linked, "").RecordActivity(settingapi.ActivitySpecStarted, "beta", nil, "b")
	events, _ := ReadActivity(root, ActivityFilter{})
	if len(events) != 2 || events[0].ProjectID != events[1].ProjectID {
		t.Fatalf("J09: %+v", events)
	}
}

// J02: an append and a read take the journal lock, so a holder keeps both
// out.
func TestTheActivityJournalLockIsTaken(t *testing.T) {
	root := activityRepo(t, "Dev")
	dir := activityGit(root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	release, err := lockActivityJournal(filepath.Join(dir, activityJournalName))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := Activities(root, "").RecordActivity(settingapi.ActivitySpecStarted, "alpha", nil, "x"); err == nil {
		t.Fatal("J02: an append ignored the held lock")
	}
	if _, err := ReadActivity(root, ActivityFilter{}); err == nil {
		t.Fatal("J02: a read ignored the held lock")
	}
}

// J10: a recorded decision is an activity event carrying it.
func TestARecordedDecisionLeavesItsActivity(t *testing.T) {
	root, store := reviewBundleFixture(t)
	now := time.Date(2026, 9, 28, 10, 0, 0, 0, time.UTC)
	bundle, err := Sealer(store).SealReviewBundle("spec:backend", now)
	if err != nil {
		t.Fatal(err)
	}
	// The journal lives in a repository; the fixture becomes one after
	// sealing.
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	att := approvedBundleAttestation(bundle, "agent:decision-event")
	att.Decision = "changes-requested"
	if _, err := Attestations(store).RecordReviewAttestation(att, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	events, err := ReadActivity(root, ActivityFilter{Spec: "backend"})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		if e.Kind == settingapi.ActivityReviewDecided && e.Payload["decision"] == "changes-requested" && e.Payload["bundle"] == bundle.BundleID {
			return
		}
	}
	t.Fatalf("J10: no decision event: %+v", events)
}
