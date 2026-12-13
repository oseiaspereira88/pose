package pose

import "testing"

// Batch round 32, N91-N94 of pose-review-resumes-an-unengaged-session.
func TestUnreadableFinalsAndProgressUpdatesAreNotAnswers(t *testing.T) {
	// N91: a completed message whose text is null or absent is unreadable.
	for _, line := range []string{
		`{"type":"item.completed","item":{"id":"i1","type":"agent_message","text":null}}`,
		`{"type":"item.completed","item":{"id":"i1","type":"agent_message"}}`,
	} {
		if delegationStreamDecodes([]byte(line + "\n")) {
			t.Errorf("N91: %s reads", line)
		}
	}
	if !delegationStreamDecodes([]byte(`{"type":"item.completed","item":{"id":"i1","type":"agent_message","text":"done"}}` + "\n")) {
		t.Error("a completed message with text is unreadable")
	}
	// N92: a result whose answer or error flag has another type is unreadable.
	for _, line := range []string{
		`{"type":"result","subtype":"success","is_error":false,"result":{"x":1}}`,
		`{"type":"result","subtype":"success","is_error":"no","result":"ok"}`,
	} {
		if delegationStreamDecodes([]byte(line + "\n")) {
			t.Errorf("N92: %s reads", line)
		}
	}
	if !delegationStreamDecodes([]byte(`{"type":"result","subtype":"success","is_error":false,"result":"ok"}` + "\n")) {
		t.Error("a well-formed result is unreadable")
	}
	// N93: a message followed by an update carrying a command is progress.
	stream := `{"type":"item.completed","item":{"id":"i1","type":"agent_message","text":"let me check"}}
{"type":"item.updated","item":{"id":"i2","type":"command_execution","command":"go test ./..."}}
{"type":"turn.completed"}
`
	if final := DelegationStreamFinal(DelegationEventsCodexJSONL, []byte(stream)); final != "" {
		t.Errorf("N93: progress was the final: %q", final)
	}
}

// N94: a wait on a session the nudge did not engage is not resumable.
func TestAnExhaustedSessionIsNotResumable(t *testing.T) {
	run := ReviewRun{RunID: "rrn-1", Status: ReviewRunInterrupted, Interruption: &ReviewInterruption{Cause: ReviewInterruptionUnengaged, Resumable: true}}
	a := DelegationAttempt{AttemptID: "a", latest: &run}
	if got, _ := DelegationWaitOutcome(a); !got.Resumable {
		t.Fatal("a fresh unengaged session is not resumable")
	}
	a.exhausted = true
	if got, _ := DelegationWaitOutcome(a); got.Resumable || got.Code != DelegationWaitInterrupted {
		t.Fatalf("N94: an exhausted session: %+v", got)
	}
}
