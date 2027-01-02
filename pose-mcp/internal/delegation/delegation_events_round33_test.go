package delegation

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

// Batch round 33, Tools11 and N103: a Claude server or MCP tool call is a
// call, so a run that used only them did not answer without engaging.
func TestServerAndMCPToolUsesAreCalls(t *testing.T) {
	for _, kind := range []string{"server_tool_use", "mcp_tool_use"} {
		stream := `{"type":"system","subtype":"init"}` + "\n" +
			`{"type":"assistant","message":{"content":[{"type":"` + kind + `","id":"s1","name":"web_search","input":{"query":"x"}}]}}` + "\n" +
			`{"type":"assistant","message":{"content":[{"type":"text","text":"done"}]}}` + "\n"
		calls := 0
		for _, ev := range NormalizeDelegationEvents(DelegationEventsClaudeStreamJSON, []byte(stream), "") {
			if ev.Kind == DelegationEventToolCall {
				calls++
			}
		}
		if calls != 1 {
			t.Errorf("Tools11 %s: %d calls, want 1", kind, calls)
		}
	}
}

// Batch round 33, Type11: a padded discriminator, top-level or nested, is
// not a readable shape.
func TestAPaddedEventTypeIsNotReadable(t *testing.T) {
	for _, e := range []map[string]any{
		{"type": "item.started ", "item": map[string]any{"type": "command_execution"}},
		{"type": "item.started", "item": map[string]any{"type": " command_execution"}},
	} {
		if delegationEventShapeReadable(e) {
			t.Errorf("Type11: %v reads as a known shape", e)
		}
	}
}
