package pose

import "testing"

// Batch round 31, N81: without provenance the classifiers still read the
// answer the dispatch selected: a startup-only stream with a refusal in the
// output file is unengaged, a tool call with a file answer completed, and a
// file draft beside a stream message is never nudged.
func TestTheSelectedAnswerIsReadWithoutProvenance(t *testing.T) {
	a := ReviewerAdapter{Events: DelegationEventsCodexJSONL, Resume: &ReviewerResume{Command: []string{"agent", "resume"}}}
	s := Store{Root: t.TempDir()}
	startup := `{"type":"thread.started","thread_id":"t1"}` + "\n" + `{"type":"turn.started"}` + "\n" + `{"type":"turn.completed"}` + "\n"
	tool := `{"type":"thread.started","thread_id":"t1"}` + "\n" + `{"type":"turn.started"}` + "\n" + `{"type":"item.started","item":{"id":"i1","type":"command_execution","command":"ls","status":"in_progress"}}` + "\n" + `{"type":"item.completed","item":{"id":"i1","type":"command_execution","command":"ls","aggregated_output":"","exit_code":0,"status":"completed"}}` + "\n" + `{"type":"turn.completed"}` + "\n"
	message := `{"type":"thread.started","thread_id":"t1"}` + "\n" + `{"type":"turn.started"}` + "\n" + `{"type":"item.completed","item":{"id":"m","type":"agent_message","text":"see the file"}}` + "\n" + `{"type":"turn.completed"}` + "\n"
	draft := "```pose-draft\n{\"schema\":\"pose.review.draft/v1\",\"decision\":\"approved\",\"findings\":[]}\n```\n"
	for _, c := range []struct {
		name, stream, output, want string
	}{
		{"startup and a file refusal", startup, "I cannot complete this review.", ReviewInterruptionUnengaged},
		{"a tool call and a file answer", tool, "the review is done", ""},
		{"a file draft beside a stream message", message, draft, ""},
	} {
		// The answer is selected as the dispatch selects it, not supplied
		// with its source (batch round 32, N95).
		run := ReviewRun{}
		if _, selected := selectReviewAnswer(&run, []byte(c.output), nil, a.Events, []byte(c.stream), 1<<20); !selected || run.Output != c.output {
			t.Fatalf("N95: %s: the output file was not selected: %q", c.name, run.Output)
		}
		classifyReviewInterruption(s.Root, &run, DispatchPlan{Config: a}, []byte(c.stream), nil, nil)
		got := ""
		if run.Interruption != nil {
			got = run.Interruption.Cause
		}
		if got != c.want {
			t.Fatalf("N81: %s was classified %q, want %q", c.name, got, c.want)
		}
	}
}
