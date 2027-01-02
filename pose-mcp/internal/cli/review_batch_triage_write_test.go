package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The triage record is written inside the worktree: a link at the record or
// at a parent directory cannot carry the write outside (batch round 15,
// triage F06).
func TestATriageRecordIsNotWrittenThroughALink(t *testing.T) {
	t.Parallel()
	outside := t.TempDir()
	victim := filepath.Join(outside, "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A linked parent directory.
	wt := t.TempDir()
	if err := os.MkdirAll(filepath.Join(wt, ".pose"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(wt, ".pose", "review-triage")); err != nil {
		t.Fatal(err)
	}
	if err := writeInsideRoot(wt, ".pose/review-triage/victim", []byte("overwritten")); err == nil {
		t.Fatal("a write through a linked parent was accepted")
	}
	// A linked record.
	wt2 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(wt2, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(wt2, "d", "r.json")); err != nil {
		t.Fatal(err)
	}
	if err := writeInsideRoot(wt2, "d/r.json", []byte("overwritten")); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(victim); string(got) != "keep" {
		t.Fatalf("the write followed the record's link: %q", got)
	}
	if info, err := os.Lstat(filepath.Join(wt2, "d", "r.json")); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("the record is not a regular file in place: %v %v", info, err)
	}
}

// --reason followed by another option takes no reason (batch round 15,
// triage F04).
func TestATriageReasonIsNotTheNextOption(t *testing.T) {
	t.Parallel()
	var out, errOut strings.Builder
	if code := cmdReviewBatchTriage(t.TempDir(), []string{"a", "N1", "wait", "--reason", "--json"}, &out, &errOut); code != 2 {
		t.Fatalf("--reason --json was accepted: %d %s %s", code, out.String(), errOut.String())
	}
}
