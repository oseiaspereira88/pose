package pose

import (
	"os"
	"strings"
	"testing"
)

func codexToolCalls(events []DelegationEvent) int {
	n := 0
	for _, e := range events {
		if e.Kind == DelegationEventToolCall {
			n++
		}
	}
	return n
}

// Batch round 31, N905, N908, N83 and N85: Codex tool evidence is read once
// per call, from an update too, and never from a reasoning start or an item
// the normalizer does not know; a line-by-line read keeps its calls.
func TestCodexToolEvidenceIsReadOncePerCall(t *testing.T) {
	field := func(v any) string { return str(v) }
	// N905: an update alone is tool work.
	update := `{"type":"item.updated","item":{"id":"c1","type":"command_execution","command":"ls","aggregated_output":"x"}}`
	if got := codexToolCalls(codexEvents([]byte(update), field)); got != 1 {
		t.Fatalf("N905: an update-only command gave %d calls", got)
	}
	// N908: a reasoning start does not hide a web search completed with its id.
	reuse := `{"type":"item.started","item":{"id":"w1","type":"reasoning"}}` + "\n" + `{"type":"item.completed","item":{"id":"w1","type":"web_search"}}`
	if got := codexToolCalls(codexEvents([]byte(reuse), field)); got != 1 {
		t.Fatalf("N908: a web search after a reasoning start gave %d calls", got)
	}
	// N83: a file change started and completed is one call; an unknown item
	// is unreadable, not a call.
	change := `{"type":"item.started","item":{"id":"f1","type":"file_change","changes":[{"kind":"add","path":"a"}]}}` + "\n" + `{"type":"item.completed","item":{"id":"f1","type":"file_change","changes":[{"kind":"add","path":"a"}]}}`
	if got := codexToolCalls(codexEvents([]byte(change), field)); got != 1 {
		t.Fatalf("N83: a file change gave %d calls", got)
	}
	if delegationEventShapeReadable(map[string]any{"type": "item.started", "item": map[string]any{"type": "session_metadata"}}) {
		t.Fatal("N83: an unknown item type was readable")
	}
	// N85: read line by line with the stream's state, a search start and
	// completion is one call, as in the whole stream.
	search := `{"type":"item.started","item":{"id":"s1","type":"web_search"}}` + "\n" + `{"type":"item.completed","item":{"id":"s1","type":"web_search"}}`
	started := map[string]bool{}
	live := 0
	for _, line := range strings.Split(search, "\n") {
		live += codexToolCalls(codexEventsWith([]byte(line), field, started))
	}
	if whole := codexToolCalls(codexEvents([]byte(search), field)); live != 1 || whole != 1 {
		t.Fatalf("N85: live %d calls, whole %d", live, whole)
	}
}

// Batch round 31, N85: the live writer keeps the stream's calls across
// lines, so a search started and completed is one live call.
func TestTheLiveCodexStreamEmitsEachCallOnce(t *testing.T) {
	s := Store{Root: t.TempDir()}
	attempt := "rat-" + strings.Repeat("a", 64)
	w := startDelegationLive(s.Root, attempt, DelegationEventsCodexJSONL, nil, "", "", 1<<20)
	if w == nil {
		t.Fatal("no live writer")
	}
	w.Write([]byte(`{"type":"item.started","item":{"id":"s1","type":"web_search"}}` + "\n" + `{"type":"item.completed","item":{"id":"s1","type":"web_search"}}` + "\n"))
	w.Close()
	raw, err := os.ReadFile(delegationLivePath(s.Root, attempt))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(raw), `"tool_call"`); n != 1 {
		t.Fatalf("N85: %d live calls for one search: %s", n, raw)
	}
}
