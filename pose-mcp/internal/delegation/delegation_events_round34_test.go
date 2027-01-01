package delegation

import (
	"bytes"
	"encoding/json"
	"testing"
)

// Batch round 34, retries Format12: an event counts as evidence only when
// the configured format decodes it: Claude events in a Codex stream are
// none, while a Claude answer carried by its result event alone is one.
func TestOnlyEventsOfTheConfiguredFormatAreEvidence(t *testing.T) {
	claude := []byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Read","input":{}}]}}` + "\n" + `{"type":"result","subtype":"success","result":"done"}` + "\n")
	if DelegationStreamHasEventOf(DelegationEventsCodexJSONL, claude) {
		t.Fatal("Format12: Claude events in a Codex stream count as evidence")
	}
	if !DelegationStreamHasEventOf(DelegationEventsClaudeStreamJSON, claude) {
		t.Fatal("Format12: Claude events in a Claude stream do not count")
	}
	resultOnly := []byte(`{"type":"result","subtype":"success","result":"the answer"}` + "\n")
	if !DelegationStreamHasEventOf(DelegationEventsClaudeStreamJSON, resultOnly) {
		t.Fatal("Format12: a Claude result-only answer does not count")
	}
	raw, err := RedactedDelegationEvents(DelegationEventsCodexJSONL, claude, "done", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	incomplete := false
	for _, line := range bytes.Split(raw, []byte("\n")) {
		var e DelegationEvent
		if json.Unmarshal(line, &e) == nil && e.Kind == DelegationEventError && e.Text == DelegationEventsIncomplete {
			incomplete = true
		}
	}
	if !incomplete {
		t.Fatalf("Format12: a Codex stream of Claude events is recorded complete: %s", raw)
	}
}

// Batch round 35, Mix13 and Block13: a line whose type only resembles the
// configured format is no evidence: a Codex thread.started before Claude
// events, or a Claude stream_event the normalizer ignores.
func TestATypeAloneIsNoEventOfTheFormat(t *testing.T) {
	claude := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Read","input":{}}]}}` + "\n" + `{"type":"result","subtype":"success","result":"done"}` + "\n"
	mixed := []byte(`{"type":"thread.started","thread_id":"th"}` + "\n" + claude)
	if DelegationStreamHasEventOf(DelegationEventsCodexJSONL, mixed) {
		t.Fatal("Mix13: a thread.started line made Claude events evidence of a Codex stream")
	}
	block := []byte(`{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"tool_use","id":"t1","name":"Read"}}}` + "\n")
	if DelegationStreamHasEventOf(DelegationEventsClaudeStreamJSON, block) {
		t.Fatal("Block13: a stream_event the normalizer ignores counted as evidence")
	}
	empty := []byte(`{"type":"item.completed","item":{"id":"i3","type":"agent_message","text":"  "}}` + "\n")
	if !DelegationStreamHasEventOf(DelegationEventsCodexJSONL, empty) {
		t.Fatal("N44: an empty Codex agent message is an event of the format")
	}
}
