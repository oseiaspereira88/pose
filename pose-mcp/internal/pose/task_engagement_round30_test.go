package pose

import "testing"

// Batch round 30, N71: a delegated task that answered directly, with no
// tool call, completed; only a review is read as unengaged.
func TestATaskThatAnswersDirectlyCompletes(t *testing.T) {
	a := ReviewerAdapter{Events: DelegationEventsCodexJSONL, Resume: &ReviewerResume{Command: []string{"agent", "resume"}}}
	stream := []byte(`{"type":"thread.started","thread_id":"t1"}` + "\n" + `{"type":"turn.started"}` + "\n" + `{"type":"item.completed","item":{"id":"m","type":"agent_message","text":"42"}}` + "\n" + `{"type":"turn.completed"}` + "\n")
	s := Store{Root: t.TempDir()}
	run := ReviewRun{Output: "42", Provenance: &ReviewRunProvenance{OutputSource: "stream-final"}}
	classifyReviewInterruption(s.Root, &run, DispatchPlan{task: true, Config: a}, stream, nil, nil)
	if run.Interruption != nil {
		t.Fatalf("N71: a task's direct answer was read as %+v", run.Interruption)
	}
	review := ReviewRun{Output: "42", Provenance: &ReviewRunProvenance{OutputSource: "stream-final"}}
	classifyReviewInterruption(s.Root, &review, DispatchPlan{Config: a}, stream, nil, nil)
	if review.Interruption == nil || review.Interruption.Cause != ReviewInterruptionUnengaged {
		t.Fatalf("fixture: the same stream of a review is not unengaged: %+v", review.Interruption)
	}
}
