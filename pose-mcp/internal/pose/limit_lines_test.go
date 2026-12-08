package pose

import (
	"strings"
	"testing"
	"time"
)

// Batch round 15, codex-limit-reset N9: a line with many matches is kept
// once, and reading it stays linear.
func TestALimitLineWithManyMatchesIsReadOnce(t *testing.T) {
	line := strings.Repeat("LIMIT ", 200000)
	plan := DispatchPlan{Config: ReviewerAdapter{Limit: &ReviewerLimit{OutputPatterns: []string{"LIMIT"}}}}
	run := ReviewRun{ExitCode: 1}
	started := time.Now()
	status, _, err := (Store{Root: t.TempDir()}).classifyReviewInterruption(&run, plan, []byte(line+"\n"), errExit1{}, nil)
	if err != nil || status != ReviewRunInterrupted {
		t.Fatalf("status %q err %v", status, err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("a line with 200000 matches took %v", elapsed)
	}
}

type errExit1 struct{}

func (errExit1) Error() string { return "exit status 1" }
