package pose

import "testing"

// Batch round 30, N805 and N806: an event whose type is not a non-empty
// string makes the stream no evidence of absence, and a tool item seen only
// completed is a tool call.
func TestToolWorkIsNeverReadAsAbsent(t *testing.T) {
	numeric := []byte(`{"type":7,"item":{"type":"command_execution","command":"ls"}}` + "\n" + `{"type":"item.completed","item":{"type":"agent_message","text":"no"}}` + "\n")
	if delegationStreamDecodes(numeric) {
		t.Fatal("N805: a numeric type passed as a readable stream")
	}
	untyped := []byte(`{"item":{"type":"command_execution"}}` + "\n")
	if delegationStreamDecodes(untyped) {
		t.Fatal("N805: an event with no type passed as a readable stream")
	}
	completedOnly := []byte(`{"type":"item.completed","item":{"id":"w1","type":"web_search","query":"x"}}` + "\n" + `{"type":"item.completed","item":{"type":"agent_message","text":"done"}}` + "\n")
	calls := 0
	for _, e := range NormalizeDelegationEvents(DelegationEventsCodexJSONL, completedOnly, "") {
		if e.Kind == DelegationEventToolCall {
			calls++
		}
	}
	if calls != 1 {
		t.Fatalf("N806: a completion-only web search gave %d tool calls", calls)
	}
	both := []byte(`{"type":"item.started","item":{"id":"w1","type":"web_search"}}` + "\n" + `{"type":"item.completed","item":{"id":"w1","type":"web_search"}}` + "\n")
	calls = 0
	for _, e := range NormalizeDelegationEvents(DelegationEventsCodexJSONL, both, "") {
		if e.Kind == DelegationEventToolCall {
			calls++
		}
	}
	if calls != 1 {
		t.Fatalf("N806: a started and completed search counted %d times", calls)
	}
}
