package delegation

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// F02 and F03: the last step is cut on a rune boundary and a long line is
// read whole.
func TestDelegationEventsKeepRunesAndLongLines(t *testing.T) {
	step := delegationStepText(DelegationEvent{Kind: DelegationEventMessage, Text: strings.Repeat("a", 66) + "é" + strings.Repeat("b", 30)})
	if !utf8.ValidString(step) {
		t.Fatalf("invalid UTF-8: %q", step)
	}
	long := `{"type":"item.completed","item":{"type":"command_execution","aggregated_output":"` + strings.Repeat("x", 17<<20) + `","exit_code":0}}` + "\n" +
		`{"type":"item.completed","item":{"type":"agent_message","text":"decision: approved"}}` + "\n"
	if got := DelegationStreamFinal(DelegationEventsCodexJSONL, []byte(long)); got != "decision: approved" {
		t.Fatalf("a line over 16 MiB hid the final message: %q", got)
	}
}
func TestDelegationEventsReportUsageLimits(t *testing.T) {
	codex := "{\"type\":\"turn.started\"}\n{\"type\":\"turn.failed\",\"error\":{\"message\":\"You've hit your usage limit. Try again at 10:45 AM.\"}}\n"
	claude := "{\"type\":\"rate_limit_event\",\"rate_limit_info\":{\"status\":\"rejected\",\"resetsAt\":1792198200},\"session_id\":\"secret-session\"}\n" +
		"{\"type\":\"result\",\"is_error\":true,\"result\":\"You've hit your session limit · resets 2:10pm\",\"session_id\":\"secret-session\"}\n"
	c := NormalizeDelegationEvents(DelegationEventsCodexJSONL, []byte(codex), "")
	if len(c) != 2 || c[1].Kind != DelegationEventUsageLimit {
		t.Fatalf("codex limit: %+v", c)
	}
	a := NormalizeDelegationEvents(DelegationEventsClaudeStreamJSON, []byte(claude), "")
	if len(a) != 2 || a[0].Kind != DelegationEventUsageLimit || a[0].ResetAt != "2026-10-17T00:50:00Z" || a[1].Kind != DelegationEventUsageLimit {
		t.Fatalf("claude limit: %+v", a)
	}
	if strings.Contains(string(EncodeDelegationEvents(a)), "secret-session") {
		t.Fatal("a normalized event carries a session reference")
	}
	errs := NormalizeDelegationEvents(DelegationEventsCodexJSONL, []byte("{\"type\":\"turn.failed\",\"error\":{\"message\":\"Selected model is at capacity.\"}}\n"), "")
	if len(errs) != 1 || errs[0].Kind != DelegationEventError {
		t.Fatalf("an error that is not a limit: %+v", errs)
	}
}

// B02 of the first review: a value hidden by a JSON escape is redacted after
// decoding, so the events never re-expose what the transcript withheld.
func TestDelegationEventsRedactDecodedValues(t *testing.T) {
	stream := `{"type":"item.started","item":{"type":"command_execution","command":"echo synthetic-token s3ssion-ref"}}` + "\n"
	out, err := RedactedDelegationEvents(DelegationEventsCodexJSONL, []byte(stream), "", []string{"synthetic-token"}, "s3ssion-ref")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "synthetic-token") || strings.Contains(string(out), "s3ssion-ref") || !strings.Contains(string(out), "[credential]") {
		t.Fatalf("decoded values leaked: %s", out)
	}
}

// B02 and N01 of the second review: every decoded field is redacted, the tool
// name too, and before it is cut, so a bound never keeps a credential's
// prefix at the head of a text nor its suffix at the tail of an output.
func TestDelegationEventsRedactEveryFieldBeforeTheBound(t *testing.T) {
	secret := "synthetic-token"
	head := strings.Repeat("x", DelegationEventTextBytes-6) + secret
	tail := secret + strings.Repeat("y", DelegationEventTextBytes-6)
	claude := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"` + secret + `","input":{}}]}}` + "\n" +
		`{"type":"assistant","message":{"content":[{"type":"text","text":"` + head + `"}]}}` + "\n"
	codex := `{"type":"item.completed","item":{"type":"command_execution","aggregated_output":"` + tail + `","exit_code":0}}` + "\n"
	for format, stream := range map[string]string{DelegationEventsClaudeStreamJSON: claude, DelegationEventsCodexJSONL: codex} {
		out, err := RedactedDelegationEvents(format, []byte(stream), "", []string{secret}, "s3ssion-ref")
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range []string{secret, "synthe", "-token"} {
			if strings.Contains(string(out), part) {
				t.Fatalf("%s: %q survived redaction: %s", format, part, out)
			}
		}
		// The tail keeps the end of the placeholder, never of the credential.
		if !strings.Contains(string(out), "ntial]") {
			t.Fatalf("%s: nothing was redacted: %s", format, out)
		}
	}
}

// N01 of the third review: a parser that trims, unquotes or joins a decoded
// value before redaction splits a credential the transcript redacts whole, so
// every value is redacted as decoded, whatever the parser does with it next.
func TestDelegationEventsRedactBeforeAParserTransforms(t *testing.T) {
	secret := " synthetic-token "
	claude := `{"type":"assistant","message":{"content":[{"type":"text","text":"` + secret + `"}]}}` + "\n" +
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":[{"type":"text","text":"` + secret + `"}]}]}}` + "\n"
	codex := `{"type":"item.started","item":{"type":"command_execution","command":"/usr/bin/bash -lc '` + secret + `'"}}` + "\n" +
		`{"type":"item.completed","item":{"type":"file_change","changes":[{"kind":"","path":"` + secret + `"}]}}` + "\n"
	for format, stream := range map[string]string{DelegationEventsClaudeStreamJSON: claude, DelegationEventsCodexJSONL: codex} {
		out, err := RedactedDelegationEvents(format, []byte(stream), "", []string{secret}, "s3ssion-ref")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(out), "synthetic-token") || !strings.Contains(string(out), "[credential]") {
			t.Fatalf("%s: a transformed value escaped redaction: %s", format, out)
		}
	}
}

// Batch round 25, resumes N3: a message the session went on working after is
// progress, not the final answer.
func TestAProgressMessageIsNotTheFinal(t *testing.T) {
	stream := `{"type":"item.completed","item":{"id":"i1","type":"agent_message","text":"Let me look at the tests."}}
{"type":"item.started","item":{"id":"i2","type":"command_execution","command":"go test","status":"in_progress"}}
{"type":"item.completed","item":{"id":"i2","type":"command_execution","command":"go test","exit_code":0,"status":"completed"}}
{"type":"turn.completed","usage":{"input_tokens":1,"cached_input_tokens":0,"output_tokens":1,"reasoning_output_tokens":0}}
`
	if got := DelegationStreamFinal(DelegationEventsCodexJSONL, []byte(stream)); got != "" {
		t.Fatalf("a progress message was taken as the final: %q", got)
	}
	final := stream + `{"type":"item.completed","item":{"id":"i3","type":"reasoning","text":"done"}}
{"type":"item.completed","item":{"id":"i4","type":"agent_message","text":"decision: approved"}}
`
	if got := DelegationStreamFinal(DelegationEventsCodexJSONL, []byte(final)); got != "decision: approved" {
		t.Fatalf("the final after the tools was lost: %q", got)
	}
}
