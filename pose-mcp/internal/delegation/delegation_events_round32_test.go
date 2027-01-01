package delegation

import "testing"

// Batch round 32, N91-N94 of pose-review-resumes-an-unengaged-session.
func TestUnreadableFinalsAndProgressUpdatesAreNotAnswers(t *testing.T) {
	// N91: a completed message whose text is null or absent is unreadable.
	for _, line := range []string{
		`{"type":"item.completed","item":{"id":"i1","type":"agent_message","text":null}}`,
		`{"type":"item.completed","item":{"id":"i1","type":"agent_message"}}`,
	} {
		if DelegationStreamDecodes([]byte(line + "\n")) {
			t.Errorf("N91: %s reads", line)
		}
	}
	if !DelegationStreamDecodes([]byte(`{"type":"item.completed","item":{"id":"i1","type":"agent_message","text":"done"}}` + "\n")) {
		t.Error("a completed message with text is unreadable")
	}
	// N92: a result whose answer or error flag has another type is unreadable.
	for _, line := range []string{
		`{"type":"result","subtype":"success","is_error":false,"result":{"x":1}}`,
		`{"type":"result","subtype":"success","is_error":"no","result":"ok"}`,
	} {
		if DelegationStreamDecodes([]byte(line + "\n")) {
			t.Errorf("N92: %s reads", line)
		}
	}
	if !DelegationStreamDecodes([]byte(`{"type":"result","subtype":"success","is_error":false,"result":"ok"}` + "\n")) {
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
