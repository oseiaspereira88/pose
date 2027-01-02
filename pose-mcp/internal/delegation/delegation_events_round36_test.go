package delegation

import (
	"bytes"
	"encoding/json"
	"testing"
)

// Batch round 36, retries File14: a Claude result event whose result is an
// empty string is an event the format decodes, as an empty Codex message
// is; a result event without a string result is not.
func TestAnEmptyClaudeResultIsAnEvent(t *testing.T) {
	empty := []byte(`{"type":"result","subtype":"success","result":""}` + "\n")
	if !DelegationStreamHasEventOf(DelegationEventsClaudeStreamJSON, empty) {
		t.Fatal("File14: an empty Claude result is no event of its stream")
	}
	if DelegationStreamHasEventOf(DelegationEventsCodexJSONL, empty) {
		t.Fatal("File14: a Claude result counts in a Codex stream")
	}
	if DelegationStreamHasEventOf(DelegationEventsClaudeStreamJSON, []byte(`{"type":"result","subtype":"success"}`+"\n")) {
		t.Fatal("File14: a result event without a result counts")
	}
	raw, err := RedactedDelegationEvents(DelegationEventsClaudeStreamJSON, empty, "", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range bytes.Split(raw, []byte("\n")) {
		var e DelegationEvent
		if json.Unmarshal(line, &e) == nil && e.Kind == DelegationEventError && e.Text == DelegationEventsIncomplete {
			t.Fatalf("File14: an empty Claude result is recorded incomplete: %s", raw)
		}
	}
}

// Batch round 37, retries Empty15: an empty result after a nested Claude
// tool_use fragment the normalizer ignores leaves the stream incomplete.
func TestAnEmptyResultDoesNotVouchForAnIgnoredFragment(t *testing.T) {
	stream := []byte(`{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"tool_use","id":"t1","name":"Read"}}}` + "\n" + `{"type":"result","subtype":"success","result":""}` + "\n")
	if DelegationStreamHasEventOf(DelegationEventsClaudeStreamJSON, stream) {
		t.Fatal("Empty15: an empty result vouched for an ignored tool fragment")
	}
}
