package delegation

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
	out, err := RedactedDelegationEvents(DelegationEventsCodexJSONL, raw, "", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte(DelegationEventsIncomplete)) {
		t.Fatalf("N501: the incomplete stream published as whole: %s", out)
	}
	whole, err := RedactedDelegationEvents(DelegationEventsCodexJSONL, raw[bytes.IndexByte(raw, '\n')+1:], "", nil, "")
	if err != nil || bytes.Contains(whole, []byte(DelegationEventsIncomplete)) {
		t.Fatalf("a whole stream was marked incomplete: %s %v", whole, err)
	}
}

// Batch round 28, N605: a known event that decodes as JSON but carries an
// unreadable payload shape is as incomplete as one that does not decode, so
// a later refusal is not published as a run that called no tool.
func TestAKnownEventWithAnUnreadableShapeMarksTheEventsIncomplete(t *testing.T) {
	refusal := `{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"I cannot complete this review."}}` + "\n"
	for _, bad := range []string{
		`{"type":"item.completed","item":"command_execution"}`,
		`{"type":"item.started","item":{"id":"i1","type":7}}`,
		`{"type":"item.completed","item":{"id":"i1","type":"file_change","changes":"all"}}`,
		`{"type":"assistant","message":{"content":[7]}}`,
	} {
		raw := []byte(bad + "\n" + refusal)
		out, err := RedactedDelegationEvents(DelegationEventsCodexJSONL, raw, "", nil, "")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(out, []byte(DelegationEventsIncomplete)) {
			t.Fatalf("N605: %s published as whole: %s", bad, out)
		}
	}
	if !DelegationStreamDecodes([]byte(`{"type":"item.completed","item":{"id":"i1","type":"command_execution","command":"ls"}}` + "\n" + refusal)) {
		t.Fatal("a readable stream was refused")
	}
}
