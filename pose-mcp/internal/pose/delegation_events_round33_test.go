package pose

import "testing"

// Batch round 33, N101: a quiet item after the answer, a todo_list update
// or completion, leaves the answer standing; tool work after it, an update
// included, still makes it progress.
func TestOnlyToolWorkAfterAnAnswerMakesItProgress(t *testing.T) {
	head := `{"type":"item.completed","item":{"id":"c1","type":"command_execution","command":"ls"}}` + "\n" +
		`{"type":"item.completed","item":{"id":"m1","type":"agent_message","text":"the draft"}}` + "\n"
	for name, tc := range map[string]struct {
		tail, final string
	}{
		"todo_list update":     {`{"type":"item.updated","item":{"id":"t1","type":"todo_list","items":[]}}`, "the draft"},
		"todo_list completion": {`{"type":"item.completed","item":{"id":"t1","type":"todo_list","items":[]}}`, "the draft"},
		"command update":       {`{"type":"item.updated","item":{"id":"c2","type":"command_execution","command":"ls"}}`, ""},
		"command start":        {`{"type":"item.started","item":{"id":"c2","type":"command_execution","command":"ls"}}`, ""},
	} {
		if got := DelegationStreamFinal(DelegationEventsCodexJSONL, []byte(head+tc.tail+"\n")); got != tc.final {
			t.Errorf("N101 %s: final %q, want %q", name, got, tc.final)
		}
	}
}
