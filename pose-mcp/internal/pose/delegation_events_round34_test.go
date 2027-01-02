package pose

import (
	"testing"

	"github.com/harne8/pose-mcp/internal/delegation"
)

// Batch round 34, N112: a structured adapter that printed only plain logs
// and wrote its refusal to the output file shows no event of its format, so
// no run without tools is inferred from it: it is not unengaged.
func TestPlainLogsOfAStructuredAdapterAreNotUnengaged(t *testing.T) {
	plan := DispatchPlan{Config: ReviewerAdapter{Events: DelegationEventsClaudeStreamJSON, Resume: &ReviewerResume{Command: []string{"claude", "--resume", "{session}"}}}}
	logs := []byte("starting\nloading the brief\ndone\n")
	if delegation.UnengagedReviewRun(interruptionInput("", plan), logs, "I cannot review this.") {
		t.Fatal("N112: plain logs of a structured adapter were taken for a run with no tool call")
	}
}
