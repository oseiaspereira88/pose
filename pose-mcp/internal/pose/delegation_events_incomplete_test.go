package pose

import (
	"bytes"
	"testing"
)

// Batch round 27, N501: a structured stream with an event that does not
// decode publishes an error event, so its events never read as a run that
// called no tool.
func TestAnUnreadableEventMarksTheEventsIncomplete(t *testing.T) {
	raw := []byte(`{"type":"item.completed","item":{"id":"i1","type":"command_exec` + "\n" +
		`{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"I cannot complete this review."}}` + "\n")
	out, err := redactedDelegationEvents(DelegationEventsCodexJSONL, raw, "", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte(DelegationEventsIncomplete)) {
		t.Fatalf("N501: the incomplete stream published as whole: %s", out)
	}
	whole, err := redactedDelegationEvents(DelegationEventsCodexJSONL, raw[bytes.IndexByte(raw, '\n')+1:], "", nil, "")
	if err != nil || bytes.Contains(whole, []byte(DelegationEventsIncomplete)) {
		t.Fatalf("a whole stream was marked incomplete: %s %v", whole, err)
	}
}
