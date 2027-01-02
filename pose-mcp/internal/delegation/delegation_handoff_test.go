package delegation

import (
	"strings"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

// R3: a command is given the exit status of its own output, paired by the
// call identifier; without one, an output is paired only when one call waits,
// and any other is listed with its command unknown, never guessed.
func TestHandoffCommandsPairOnlyWhatIsKnown(t *testing.T) {
	two, zero := 2, 0
	interleaved := []DelegationEvent{
		{Kind: DelegationEventToolCall, Text: "test-A", Call: "a"}, {Kind: DelegationEventToolCall, Text: "test-B", Call: "b"},
		{Kind: DelegationEventToolOutput, ExitCode: &two, Call: "a"}, {Kind: DelegationEventToolOutput, ExitCode: &zero, Call: "b"},
	}
	got := strings.Join(handoffCommands(interleaved), "\n")
	if got != "> `test-A` → exit 2\n> `test-B` → exit 0" {
		t.Fatalf("interleaved by identifier: %s", got)
	}
	anonymous := []DelegationEvent{
		{Kind: DelegationEventToolCall, Text: "test-A"}, {Kind: DelegationEventToolCall, Text: "test-B"},
		{Kind: DelegationEventToolOutput, ExitCode: &two}, {Kind: DelegationEventToolOutput, ExitCode: &zero},
		{Kind: DelegationEventToolCall, Text: "test-C"}, {Kind: DelegationEventToolOutput, ExitCode: &zero},
	}
	got = strings.Join(handoffCommands(anonymous), "\n")
	for _, want := range []string{"> `test-A` → exit unknown", "> `test-B` → exit unknown", "> `(an output whose command is not known)` → exit 2", "> `test-C` → exit 0"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "test-B` → exit 2") || strings.Contains(got, "test-A` → exit 0") {
		t.Fatalf("a status was guessed:\n%s", got)
	}
	// An identified call still waiting makes an anonymous output ambiguous,
	// and calls sharing an identifier are told apart by none.
	for name, events := range map[string][]DelegationEvent{
		"identified and anonymous": {{Kind: DelegationEventToolCall, Text: "test-A", Call: "a"}, {Kind: DelegationEventToolCall, Text: "test-B"}, {Kind: DelegationEventToolOutput, ExitCode: &two}},
		"shared identifier":        {{Kind: DelegationEventToolCall, Text: "test-A", Call: "x"}, {Kind: DelegationEventToolCall, Text: "test-B", Call: "x"}, {Kind: DelegationEventToolOutput, Call: "x", ExitCode: &two}},
	} {
		got := strings.Join(handoffCommands(events), "\n")
		if !strings.Contains(got, "> `test-A` → exit unknown") || !strings.Contains(got, "> `test-B` → exit unknown") || !strings.Contains(got, "not known)` → exit 2") {
			t.Fatalf("%s: a status was guessed:\n%s", name, got)
		}
	}
	// A status the stream did not record is unknown, not a success.
	stream := []byte(`{"type":"item.started","item":{"type":"command_execution","id":"a","command":"test-A"}}
{"type":"item.completed","item":{"type":"command_execution","id":"a","exit_code":null}}
`)
	if got := strings.Join(handoffCommands(NormalizeDelegationEvents(DelegationEventsCodexJSONL, stream, "")), "\n"); got != "> `test-A` → exit unknown" {
		t.Fatalf("an absent exit status: %s", got)
	}
}

// R4: a run verifies against the renderer version it recorded; one recorded
// before versions existed verifies against any of the renderers that may have
// made it, and a versioned run never against a legacy one.
func TestHandoffSectionVerifiesByRecordedRenderer(t *testing.T) {
	two := 2
	events := []DelegationEvent{{Kind: DelegationEventToolCall, Text: "test-A", Call: "a"}, {Kind: DelegationEventToolCall, Text: "test-B"}, {Kind: DelegationEventToolOutput, ExitCode: &two}}
	prior := ReviewRun{RunID: "rrn-0123456789abcdef", Adapter: "a", Status: ReviewRunInterrupted, Interruption: &ReviewInterruption{Cause: "usage-limit"}, EventsDigest: "sha256:x"}
	legacy := renderHandoffSectionWith(prior, events, nil, handoffCommandsV1)
	current := RenderHandoffSection(prior, events, nil)
	if legacy == current {
		t.Fatal("the fixture does not tell the renderers apart")
	}
	for _, c := range []struct {
		version int
		section string
		want    bool
	}{{0, legacy, true}, {0, renderHandoffSectionWith(prior, events, nil, handoffCommandsV0), true}, {0, current, true}, {HandoffRenderer, current, true}, {HandoffRenderer, legacy, false}, {7, current, false}} {
		run := ReviewRun{HandoffRenderer: c.version, HandoffDigest: core.DigestBytes([]byte(c.section))}
		if got := HandoffSectionMatching(run, prior, events, nil); (got == c.section) != c.want {
			t.Fatalf("version %d: matched=%v, want %v", c.version, got == c.section, c.want)
		}
	}
}

// R2, D1: the attempt's budget is the opening agent's, whatever agent
// continues it; its default applies when it declares none.
func TestAttemptContinuationBudgetIsTheOpeningAgents(t *testing.T) {
	at := func(start string, d time.Duration) (string, string) {
		s, _ := time.Parse(time.RFC3339Nano, start)
		return s.Format(time.RFC3339Nano), s.Add(d).Format(time.RFC3339Nano)
	}
	s1, e1 := at("2026-10-26T10:00:00Z", 2*time.Minute)
	s2, e2 := at("2026-10-26T11:00:00Z", 3*time.Minute)
	runs := []ReviewRun{
		{RunID: "r1", AttemptID: "rat-1", Adapter: "small", StartedAt: s1, EndedAt: e1},
		{RunID: "r2", AttemptID: "rat-1", Adapter: "large", HandsOffFrom: "r1", StartedAt: s2, EndedAt: e2},
	}
	policy := ReviewersPolicy{Adapters: map[string]ReviewerAdapter{
		"small": {Resume: &ReviewerResume{MaxResumes: 1, MaxWallTime: "4m"}},
		"large": {Resume: &ReviewerResume{MaxResumes: 10, MaxWallTime: "10h"}},
	}}
	count, spent, limit, total, err := AttemptContinuationBudget(runs, runs[1], policy)
	if err != nil || count != 1 || spent != 5*time.Minute || limit != 1 || total != 4*time.Minute {
		t.Fatalf("budget: %d %s %d %s %v", count, spent, limit, total, err)
	}
	policy.Adapters["small"] = ReviewerAdapter{}
	if _, _, limit, total, _ := AttemptContinuationBudget(runs, runs[1], policy); limit != 3 || total != time.Hour {
		t.Fatalf("defaults: %d %s", limit, total)
	}
	delete(policy.Adapters, "small")
	if _, _, _, _, err := AttemptContinuationBudget(runs, runs[1], policy); err == nil {
		t.Fatal("an attempt whose opening agent is gone was budgeted")
	}
}
