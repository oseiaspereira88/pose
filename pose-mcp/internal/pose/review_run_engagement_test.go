package pose

import "testing"

// Batch round 24 of pose-review-resumes-an-unengaged-session: an absence
// is read only from a stream decoded whole (Nudge-R1-Events), and the
// no-final ask needs positive evidence of the reviewer's work
// (Nudge-NoFinal).
func TestEngagementIsReadOnlyFromAWholeStream(t *testing.T) {
	plan := DispatchPlan{Config: ReviewerAdapter{Events: DelegationEventsCodexJSONL, Resume: &ReviewerResume{Command: []string{"codex", "resume", "{session}"}}}}
	answer := `{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"I cannot complete this review."}}`
	tool := `{"type":"item.completed","item":{"id":"i1","type":"command_execution","command":"ls","aggregated_output":"","exit_code":0,"status":"completed"}}`
	if !unengagedReviewRun(plan, []byte(answer+"\n"), "") {
		t.Fatal("an answer without a tool call was not unengaged")
	}
	if unengagedReviewRun(plan, []byte(answer+"\n"+`{"type":"item.completed","item":{"id":"i1","type":"command_exec`+"\n"), "") {
		t.Fatal("an unreadable event was read as no tool call")
	}
	if noFinalReviewRun(plan, []byte(`{"type":"thread.started","thread_id":"t"}`+"\n"+`{"type":"turn.started"}`+"\n"), "") {
		t.Fatal("a startup-only stream was told the review was done")
	}
	if noFinalReviewRun(plan, []byte(tool+"\n"+`{"type":"item.comp`+"\n"), "") {
		t.Fatal("an unreadable stream was told the review was done")
	}
	if !noFinalReviewRun(plan, []byte(tool+"\n"), "") {
		t.Fatal("a stream with the reviewer's work and no final message was not asked for it")
	}
}

// Batch round 24, Nudge-R2-History: the nudge is read from the session's
// record: a session resumed for a usage limit is still owed it, and one
// nudged earlier in its chain is not nudged again.
func TestASessionIsNudgedOnce(t *testing.T) {
	runs := []ReviewRun{
		{RunID: "a"},
		{RunID: "b", Resumes: "a"},               // resumed for a usage limit
		{RunID: "c", Resumes: "b", Nudged: true}, // the nudge
		{RunID: "d", Resumes: "c"},               // a later resume of the same session
	}
	if ReviewSessionNudged(runs, runs[1]) {
		t.Fatal("a session resumed only for a usage limit counted as nudged")
	}
	if !ReviewSessionNudged(runs, runs[3]) {
		t.Fatal("a session nudged earlier in its chain was owed another nudge")
	}
}
