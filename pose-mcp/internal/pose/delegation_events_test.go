package pose

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/harne8/pose-mcp/internal/delegation"
)

// The same session as each vendor records it: one turn, one shell command
// that succeeds, one agent message. Synthetic, shaped after recorded streams.
const codexStreamFixture = `{"type":"thread.started","thread_id":"0199-aaaa"}
{"type":"turn.started"}
{"type":"item.started","item":{"id":"item_1","type":"command_execution","command":"/usr/bin/bash -lc 'git status --short'","status":"in_progress"}}
{"type":"item.completed","item":{"id":"item_1","type":"command_execution","command":"/usr/bin/bash -lc 'git status --short'","aggregated_output":"","exit_code":0,"status":"completed"}}
{"type":"item.completed","item":{"id":"item_2","type":"agent_message","text":"decision: approved"}}
{"type":"turn.completed","usage":{"input_tokens":10,"output_tokens":2}}
`

const claudeStreamFixture = `{"type":"system","subtype":"init","session_id":"5f0c-bbbb","model":"claude-opus-5-5"}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"git status --short"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"","is_error":false}]}}
{"type":"assistant","message":{"content":[{"type":"text","text":"decision: approved"}]}}
{"type":"result","subtype":"success","is_error":false,"result":"decision: approved","session_id":"5f0c-bbbb"}
`

func eventShape(events []DelegationEvent) []string {
	out := []string{}
	for _, e := range events {
		code := ""
		if e.ExitCode != nil {
			code = "exit=" + string(rune('0'+*e.ExitCode))
		}
		out = append(out, strings.Join(strings.Fields(e.Kind+" "+e.Tool+" "+e.Text+" "+code), " "))
	}
	return out
}

// R9: recorded Codex and Claude streams normalize to the same event sequence.
func TestDelegationEventsAreTheSameForBothVendors(t *testing.T) {
	codex := delegation.NormalizeDelegationEvents(DelegationEventsCodexJSONL, []byte(codexStreamFixture), delegation.DelegationStreamFinal(DelegationEventsCodexJSONL, []byte(codexStreamFixture)))
	claude := delegation.NormalizeDelegationEvents(DelegationEventsClaudeStreamJSON, []byte(claudeStreamFixture), delegation.DelegationStreamFinal(DelegationEventsClaudeStreamJSON, []byte(claudeStreamFixture)))
	want := []string{"turn", "tool_call shell git status --short", "tool_output shell exit=0", "message decision: approved", "final decision: approved"}
	if got := eventShape(codex); !reflect.DeepEqual(got, want) {
		t.Fatalf("codex: %q", got)
	}
	if got := eventShape(claude); !reflect.DeepEqual(got, want) {
		t.Fatalf("claude: %q", got)
	}
	for i, e := range codex {
		if e.Version != DelegationEventSchemaVersion || e.Seq != i+1 {
			t.Fatalf("event %d is not versioned and sequenced: %+v", i, e)
		}
	}
}

// R9: plain and unknown formats yield only the final message; log lines and
// malformed JSON on the same channel are skipped; texts are bounded.
func TestDelegationEventsArePlainAndBounded(t *testing.T) {
	if got := delegation.NormalizeDelegationEvents(DelegationEventsPlain, []byte("anything\n"), "done"); len(got) != 1 || got[0].Kind != DelegationEventFinal {
		t.Fatalf("plain: %+v", got)
	}
	if got := delegation.NormalizeDelegationEvents("", nil, ""); len(got) != 0 {
		t.Fatalf("no format and no final: %+v", got)
	}
	noisy := "2026-10-26 WARN something\n{not json\n" + codexStreamFixture
	if got := delegation.NormalizeDelegationEvents(DelegationEventsCodexJSONL, []byte(noisy), ""); len(got) != 4 {
		t.Fatalf("noise was not skipped: %+v", got)
	}
	long := strings.Repeat("é", delegation.DelegationEventTextBytes)
	got := delegation.NormalizeDelegationEvents(DelegationEventsPlain, nil, long)
	if len(got[0].Text) > delegation.DelegationEventTextBytes+8 || !strings.HasSuffix(got[0].Text, "…") {
		t.Fatalf("an unbounded text: %d bytes", len(got[0].Text))
	}
	if !strings.HasPrefix(delegation.BoundEventTail(long), "… ") {
		t.Fatal("a tool output tail is not marked as cut")
	}
}

// R9: the events file is bound to its run; a changed file is refused.
func TestDelegationEventsAreBoundToTheRecord(t *testing.T) {
	root := t.TempDir()
	s := Store{Root: root}
	dir, err := ensureReviewArtifactDir(root, reviewRunsDir, true)
	if err != nil {
		t.Fatal(err)
	}
	events := delegation.EncodeDelegationEvents(delegation.NormalizeDelegationEvents(DelegationEventsCodexJSONL, []byte(codexStreamFixture), "decision: approved"))
	if err := publishDelegationEvents(dir, "rrn-0000000000000001", events); err != nil {
		t.Fatal(err)
	}
	run := ReviewRun{RunID: "rrn-0000000000000001", EventsDigest: digestBytes(events)}
	read, err := (DelegationActivity{Root: s.Root}).ReadDelegationEvents(run)
	if err != nil || len(read) != 5 {
		t.Fatalf("read: %v %+v", err, read)
	}
	if err := os.WriteFile(dir+"/rrn-0000000000000001.events.ndjson", append(events, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (DelegationActivity{Root: s.Root}).ReadDelegationEvents(run); err == nil {
		t.Fatal("events that are not the bound bytes were read")
	}
}

// N02 of the second review: the reader admits every events file the writer
// publishes.
func TestDelegationEventsReadWhatTheWriterPublishes(t *testing.T) {
	root := t.TempDir()
	dir, err := ensureReviewArtifactDir(root, reviewRunsDir, true)
	if err != nil {
		t.Fatal(err)
	}
	var stream strings.Builder
	for i := 0; i < 300; i++ {
		stream.WriteString(`{"type":"item.completed","item":{"type":"agent_message","text":"` + strings.Repeat("m", delegation.DelegationEventTextBytes) + `"}}` + "\n")
	}
	events := delegation.EncodeDelegationEvents(delegation.NormalizeDelegationEvents(DelegationEventsCodexJSONL, []byte(stream.String()), ""))
	if len(events) <= reviewLedgerMaxBytes {
		t.Fatalf("the fixture is %d bytes, not over the ledger bound", len(events))
	}
	if err := publishDelegationEvents(dir, "rrn-0000000000000002", events); err != nil {
		t.Fatal(err)
	}
	read, err := (DelegationActivity{Root: root}).ReadDelegationEvents(ReviewRun{RunID: "rrn-0000000000000002", EventsDigest: digestBytes(events)})
	if err != nil || len(read) != 300 {
		t.Fatalf("published events are unreadable: %v (%d)", err, len(read))
	}
}
