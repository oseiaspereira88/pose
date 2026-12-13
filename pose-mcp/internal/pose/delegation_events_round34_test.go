package pose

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
	if delegationStreamHasEventOf(DelegationEventsCodexJSONL, claude) {
		t.Fatal("Format12: Claude events in a Codex stream count as evidence")
	}
	if !delegationStreamHasEventOf(DelegationEventsClaudeStreamJSON, claude) {
		t.Fatal("Format12: Claude events in a Claude stream do not count")
	}
	resultOnly := []byte(`{"type":"result","subtype":"success","result":"the answer"}` + "\n")
	if !delegationStreamHasEventOf(DelegationEventsClaudeStreamJSON, resultOnly) {
		t.Fatal("Format12: a Claude result-only answer does not count")
	}
	raw, err := redactedDelegationEvents(DelegationEventsCodexJSONL, claude, "done", nil, "")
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
