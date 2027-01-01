package pose

import (
	"testing"

	"github.com/harne8/pose-mcp/internal/delegation"
)

// Batch round 24 of pose-review-resumes-an-unengaged-session: an absence
// is read only from a stream decoded whole (Nudge-R1-Events), and the
// no-final ask needs positive evidence of the reviewer's work
// (Nudge-NoFinal).
func TestEngagementIsReadOnlyFromAWholeStream(t *testing.T) {
	plan := DispatchPlan{Config: ReviewerAdapter{Events: DelegationEventsCodexJSONL, Resume: &ReviewerResume{Command: []string{"codex", "resume", "{session}"}}}}
	answer := `{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"I cannot complete this review."}}`
	tool := `{"type":"item.completed","item":{"id":"i1","type":"command_execution","command":"ls","aggregated_output":"","exit_code":0,"status":"completed"}}`
	if !delegation.UnengagedReviewRun(interruptionInput("", plan), []byte(answer+"\n"), "") {
		t.Fatal("an answer without a tool call was not unengaged")
	}
	if delegation.UnengagedReviewRun(interruptionInput("", plan), []byte(answer+"\n"+`{"type":"item.completed","item":{"id":"i1","type":"command_exec`+"\n"), "") {
		t.Fatal("an unreadable event was read as no tool call")
	}
	if delegation.NoFinalReviewRun(interruptionInput("", plan), []byte(`{"type":"thread.started","thread_id":"t"}`+"\n"+`{"type":"turn.started"}`+"\n"), "") {
		t.Fatal("a startup-only stream was told the review was done")
	}
	if delegation.NoFinalReviewRun(interruptionInput("", plan), []byte(tool+"\n"+`{"type":"item.comp`+"\n"), "") {
		t.Fatal("an unreadable stream was told the review was done")
	}
	if !delegation.NoFinalReviewRun(interruptionInput("", plan), []byte(tool+"\n"), "") {
		t.Fatal("a stream with the reviewer's work and no final message was not asked for it")
	}
}

// Batch round 26, resumes N31 and N33: an answer that only mentions the
// draft marker is still unengaged, and a Claude result-only answer counts
// as an answer.
func TestAMentionOfTheDraftIsNoDraftAndAResultIsAnAnswer(t *testing.T) {
	plan := DispatchPlan{Config: ReviewerAdapter{Events: DelegationEventsCodexJSONL, Resume: &ReviewerResume{Command: []string{"codex", "resume", "{session}"}}}}
	answer := `{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"I will not write a pose-draft block."}}`
	if !delegation.UnengagedReviewRun(interruptionInput("", plan), []byte(answer+"\n"), "I will not write a pose-draft block.") {
		t.Fatal("N31: a mention of pose-draft was read as a draft")
	}
	claude := DispatchPlan{Config: ReviewerAdapter{Events: DelegationEventsClaudeStreamJSON, Resume: &ReviewerResume{Command: []string{"claude", "--resume", "{session}"}}}}
	result := `{"type":"result","subtype":"success","is_error":false,"result":"I cannot complete this review."}`
	if !delegation.UnengagedReviewRun(interruptionInput("", claude), []byte(result+"\n"), "I cannot complete this review.") {
		t.Fatal("N33: a result-only answer was not read as an answer")
	}
}

// Batch round 26, retries N401: a plain stream proves no absence of tools.
func TestAPlainStreamIsNeverUnengaged(t *testing.T) {
	plan := DispatchPlan{Config: ReviewerAdapter{Events: DelegationEventsPlain, Resume: &ReviewerResume{Command: []string{"agent", "resume", "{session}"}}}}
	if delegation.UnengagedReviewRun(interruptionInput("", plan), []byte("I cannot complete this review.\n"), "I cannot complete this review.") {
		t.Fatal("N401: a plain answer was read as a run with no tool call")
	}
}
