package pose

import (
	"os"
	"strings"
	"testing"
)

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
