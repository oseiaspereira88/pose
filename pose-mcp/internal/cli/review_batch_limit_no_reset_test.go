package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	posemodel "github.com/harne8/pose-mcp/internal/pose"
)

// Batch round 28, N703: a typed usage limit with no session to resume stops
// the batch even when the reviewer gives no reset time; the next group is not
// dispatched behind it.
func TestAUsageLimitWithoutAResetStillStopsTheBatch(t *testing.T) {
	t.Parallel()
	limit := filepath.Join(t.TempDir(), "limited")
	if err := os.WriteFile(limit, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	root := batchInstance(t, limit)
	path := filepath.Join(root, ".pose/policy/delegation.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	i := strings.Index(text, `,
      "resume": {"command":`)
	j := strings.Index(text[i:], "}}")
	if i < 0 || j < 0 {
		t.Fatal("fixture: no resume declaration to remove")
	}
	text = text[:i] + text[i+j+1:]
	text = strings.Replace(text, `"session": {"pattern": "session: (\\S+)"},`, "", 1)
	without := regexp.MustCompile(`try again at [^.']*\.`).ReplaceAllString(text, "try again later.")
	if without == text {
		t.Fatal("fixture: no reset time to remove")
	}
	if err := os.WriteFile(path, []byte(without), 0o644); err != nil {
		t.Fatal(err)
	}
	groupGit(t, root, "commit", "-q", "-am", "no resume, no reset", "-m", "POSE-Spec: batchspec")
	if code, _, out := runBatch(t, root, "prepare", "--trailer", "batchspec", "--lead", "openai/implementation-model"); code != 0 {
		t.Fatalf("prepare: %s", out)
	}
	_, doc, out := runBatch(t, root, "run", "--agent", "approver")
	limited := 0
	for _, s := range doc.Batch.Scopes {
		if s.UsageLimited {
			limited++
			if s.State != batchNotStarted || s.ResetAt != "" {
				t.Fatalf("fixture: the limited member is %+v", s)
			}
		}
	}
	if limited == 0 {
		t.Fatalf("fixture: no member stopped at the limit: %s", out)
	}
	runs, _, _ := posemodel.ReviewRuns(posemodel.Store{Root: doc.Batch.Worktree}).ReadReviewRuns("")
	if len(runs) != 1 {
		t.Fatalf("N703: %d runs were dispatched behind a usage limit with no reset: %s", len(runs), out)
	}
}

// N703: the stop is decided by the typed limit, not by its reset metadata.
func TestAUsageLimitedMemberStopsTheBatchWithoutAReset(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		s    reviewBatchScope
		stop bool
	}{
		{reviewBatchScope{State: batchNotStarted, UsageLimited: true}, true},
		{reviewBatchScope{State: batchNotStarted, ResetAt: "2099-01-01T00:00:00Z"}, true},
		{reviewBatchScope{State: batchNotStarted}, false},
		{reviewBatchScope{State: batchInterrupted}, true},
		{reviewBatchScope{State: batchInterrupted, Nudge: true}, false},
		{reviewBatchScope{State: batchApproved}, false},
	} {
		if got := memberStopsBatch(&tc.s); got != tc.stop {
			t.Errorf("N703: %+v stops the batch: %v, want %v", tc.s, got, tc.stop)
		}
	}
}
