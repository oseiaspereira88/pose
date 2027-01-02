package pose

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/harne8/pose-mcp/internal/delegation"
)

func continuityAdapter() ReviewerAdapter {
	return ReviewerAdapter{Command: []string{"fake"}, Vendor: "fixture", Model: "fixture", Limit: &ReviewerLimit{ExitCodes: []int{75}, ResetPattern: `reset: (\S+)`}, Session: &ReviewerSession{Pattern: `session: (\S+)`}, Resume: &ReviewerResume{Command: []string{"fake", "{session}"}}}
}
func TestRunContinuityClassificationAndWait(t *testing.T) {
	s := Store{Root: t.TempDir()}
	a := continuityAdapter()
	run := ReviewRun{ExitCode: 75}
	text := []byte("session: private-ref\nreset: 2030-01-01T00:00:00Z\npartial draft")
	status, _, e := classifyReviewInterruption(s.Root, &run, DispatchPlan{Config: a}, text, errors.New("exit75"), nil)
	if e != nil || status != ReviewRunInterrupted || run.Interruption.Cause != "usage-limit" || !run.Interruption.Resumable {
		t.Fatalf("classification: %+v %v", run, e)
	}
	session, e := readReviewSession(s.Root, run.SessionDigest)
	if e != nil || session != "private-ref" {
		t.Fatal(session, e)
	}
	info, e := os.Stat(filepath.Join(s.Root, reviewPrivateDir, strings.TrimPrefix(run.SessionDigest, "sha256:")+".session"))
	if e != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, e)
	}
	now := time.Date(2029, 12, 31, 23, 59, 59, 0, time.UTC)
	if d, e := ReviewResumeDelay(run, now, 2*time.Second, time.Second/2); e != nil || d != 1500*time.Millisecond {
		t.Fatal(d, e)
	}
	if _, e := ReviewResumeDelay(run, now, time.Second, time.Second/2); e == nil {
		t.Fatal("reset over bound accepted")
	}
	if _, e := ReviewResumeDelay(ReviewRun{}, now, time.Hour, 0); e == nil {
		t.Fatal("unknown reset accepted")
	}
	for _, ctx := range []error{context.Canceled, context.DeadlineExceeded} {
		r := ReviewRun{ExitCode: -1}
		status, _, e := classifyReviewInterruption(s.Root, &r, DispatchPlan{Config: ReviewerAdapter{}}, nil, ctx, ctx)
		if e != nil || status != ReviewRunInterrupted || r.Interruption.Cause != "unknown" || r.Interruption.Resumable {
			t.Fatal(r, e)
		}
	}
	r := ReviewRun{ExitCode: 75}
	_, _, e = classifyReviewInterruption(s.Root, &r, DispatchPlan{Config: ReviewerAdapter{}}, []byte("usage limit"), errors.New("exit"), nil)
	if e != nil || r.Interruption != nil {
		t.Fatal("undeclared vendor text became limit")
	}
	a.Limit.OutputPatterns = []string{"LIMIT"}
	r = ReviewRun{ExitCode: 0}
	status, _, e = classifyReviewInterruption(s.Root, &r, DispatchPlan{Config: a}, []byte("LIMIT"), nil, nil)
	if e != nil || status != ReviewRunInterrupted {
		t.Fatal("declared zero-exit output limit ignored", e)
	}
}
func TestRunContinuityPolicyAndPartialIntegrity(t *testing.T) {
	a := continuityAdapter()
	a.Session.Pattern = "bad["
	if delegation.ValidateContinuityAdapter(a) == nil {
		t.Fatal("bad regexp accepted")
	}
	a = continuityAdapter()
	a.Session.Pattern = "(a)(b)"
	if delegation.ValidateContinuityAdapter(a) == nil {
		t.Fatal("ambiguous capture accepted")
	}
	a = continuityAdapter()
	a.Resume.Command = []string{"sh", "-c", "{session}"}
	if delegation.ValidateContinuityAdapter(a) == nil {
		t.Fatal("session executable code accepted")
	}
	a = continuityAdapter()
	a.Resume.MaxResumes = 101
	if delegation.ValidateContinuityAdapter(a) == nil {
		t.Fatal("unbounded resumes accepted")
	}
	r := ReviewRun{Status: ReviewRunInterrupted, Interruption: &ReviewInterruption{Cause: "unknown"}, Output: "decision: rejected"}
	r.PartialDigest = digestBytes([]byte(r.Output))
	if e := validateContinuityRun(r); e != nil {
		t.Fatal(e)
	}
	r.Output = "changed"
	if validateContinuityRun(r) == nil {
		t.Fatal("partial rewrite accepted")
	}
	if _, e := delegation.CaptureReviewValue(`session: (\S+)`, "session: a\nsession: b"); e == nil {
		t.Fatal("ambiguous sessions accepted")
	}
}
func TestRunContinuityExclusiveClaimAndRewrittenPredecessor(t *testing.T) {
	s := Store{Root: t.TempDir()}
	prior := ReviewRun{RunID: "rrn-predecessor", AttemptID: "rat-attempt"}
	var winners atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if claimReviewContinuation(s.Root, prior, time.Unix(0, 0)) == nil {
				winners.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if winners.Load() != 1 {
		t.Fatal("claim winners", winners.Load())
	}
	if _, e := existingReviewContinuation(s.Root, prior, nil); e == nil || !strings.Contains(e.Error(), "pending") {
		t.Fatal("pending claim not visible", e)
	}
	prior.Output = "rewritten"
	if _, e := existingReviewContinuation(s.Root, prior, nil); e == nil || !strings.Contains(e.Error(), "changed") {
		t.Fatal("rewritten predecessor accepted", e)
	}
	raw, _ := json.Marshal(prior)
	if strings.Contains(string(raw), "private-ref") {
		t.Fatal("private material in public run")
	}
}

// A Claude run that fails after its stream reports a rejected usage limit is
// interrupted by the limit, with the stream's reset instant, although the
// Claude profiles declare no limit pattern (observed 2026-12-04: the batch
// review's Sonnet runs were recorded as failed).
func TestRunContinuityReadsTheClaudeRateLimitEvent(t *testing.T) {
	s := Store{Root: t.TempDir()}
	a := ReviewerAdapter{Command: []string{"claude"}, Vendor: "anthropic", Model: "claude-sonnet-5-5", Events: "claude-stream-json",
		Session: &ReviewerSession{Pattern: `(?m)^\{"type"\s*:\s*"system"\s*,\s*"subtype"\s*:\s*"init"[^\n]*"session_id"\s*:\s*"([^"\r\n]+)"`},
		Resume:  &ReviewerResume{Command: []string{"claude", "--resume", "{session}"}}}
	text := []byte(`{"type":"system","subtype":"init","session_id":"sess-1"}
{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","resetsAt":1796413800,"rateLimitType":"five_hour"}}
{"type":"result","is_error":true,"result":"limit"}
`)
	run := ReviewRun{ExitCode: 1}
	status, _, e := classifyReviewInterruption(s.Root, &run, DispatchPlan{Config: a}, text, errors.New("exit status 1"), nil)
	if e != nil || status != ReviewRunInterrupted || run.Interruption == nil || run.Interruption.Cause != "usage-limit" || run.Interruption.ResetAt == "" {
		t.Fatalf("a Claude usage limit was not an interruption: %s %+v %v", status, run.Interruption, e)
	}
	// Without the rejected event, the failure stays a failure.
	plain := ReviewRun{ExitCode: 1}
	status, _, e = classifyReviewInterruption(s.Root, &plain, DispatchPlan{Config: a}, []byte(`{"type":"system","subtype":"init","session_id":"sess-2"}`+"\n"), errors.New("exit status 1"), nil)
	if e != nil || status != ReviewRunFailed {
		t.Fatalf("an ordinary failure was reclassified: %s %v", status, e)
	}
}

// Spec pose-codex-limit-reset-is-read R3: a limit the profile's patterns find,
// with no reset pattern match and no limit event, takes its reset from the
// vendor's own "try again at" text.
func TestALimitFoundByPatternReadsItsResetFromTheText(t *testing.T) {
	s := Store{Root: t.TempDir()}
	a := continuityAdapter()
	// The limit is found by the profile's pattern alone: no declared exit
	// code, no reset pattern (batch round 15, codex-limit-reset N12).
	a.Limit = &ReviewerLimit{OutputPatterns: []string{`(?i)you've hit your usage limit`}}
	run := ReviewRun{ExitCode: 1}
	text := []byte("session: private-ref\nYou've hit your usage limit. ... or try again at 11:26 PM.\n")
	status, _, e := classifyReviewInterruption(s.Root, &run, DispatchPlan{Config: a}, text, errors.New("exit status 1"), nil)
	if e != nil || status != ReviewRunInterrupted || run.Interruption == nil || run.Interruption.ResetAt == "" {
		t.Fatalf("the reset was not read from the text: %+v %v", run.Interruption, e)
	}
}

// Batch round 14: a completed Codex review that read the vendor's limit
// wording in a command's output, and quoted it, was not limited; the same
// wording in the vendor's own error event is.
func TestALimitPatternReadsOnlyTheVendorsOwnText(t *testing.T) {
	s := Store{Root: t.TempDir()}
	a := ReviewerAdapter{Command: []string{"codex"}, Vendor: "openai", Model: "m", Events: DelegationEventsCodexJSONL,
		Limit:   &ReviewerLimit{OutputPatterns: []string{`(?i)you've hit your usage limit`}},
		Session: &ReviewerSession{Pattern: `"thread_id":"([^"]+)"`}, Resume: &ReviewerResume{Command: []string{"codex", "resume", "{session}"}}}
	quoted := `{"type":"thread.started","thread_id":"t-1"}
{"type":"turn.started"}
{"type":"item.completed","item":{"id":"i1","type":"command_execution","command":"git show","aggregated_output":"You've hit your usage limit. try again at 11:26 PM.","exit_code":0}}
{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"The fixture says: You've hit your usage limit."}}
{"type":"turn.completed","usage":{}}
`
	run := ReviewRun{ExitCode: 0}
	status, _, err := classifyReviewInterruption(s.Root, &run, DispatchPlan{Config: a}, []byte(quoted), nil, nil)
	if err != nil || status == ReviewRunInterrupted || run.Interruption != nil {
		t.Fatalf("a quoted limit stopped a completed run: %s %+v %v", status, run.Interruption, err)
	}
	limited := `{"type":"thread.started","thread_id":"t-2"}
{"type":"turn.started"}
{"type":"error","message":"You've hit your usage limit. Try again at 11:26 PM."}
{"type":"turn.failed","error":{"message":"You've hit your usage limit."}}
`
	run = ReviewRun{ExitCode: 1}
	status, _, err = classifyReviewInterruption(s.Root, &run, DispatchPlan{Config: a}, []byte(limited), errors.New("exit status 1"), nil)
	if err != nil || status != ReviewRunInterrupted || run.Interruption == nil || run.Interruption.Cause != "usage-limit" {
		t.Fatalf("the vendor's own limit was not a limit: %s %+v %v", status, run.Interruption, err)
	}
}

// Batch round 14 of pose-codex-limit-reset-is-read, N1: the reset is read
// from the line the profile's limit pattern matched, never from an earlier
// agent message quoting another time.
func TestTheResetComesFromTheVendorNotice(t *testing.T) {
	s := Store{Root: t.TempDir()}
	a := continuityAdapter()
	a.Limit.ResetPattern = ""
	a.Limit.ExitCodes = nil
	a.Limit.OutputPatterns = []string{`hit your usage limit`}
	run := ReviewRun{ExitCode: 1}
	text := []byte("session: private-ref\nagent: the docs say try again at 3:00 AM\nYou've hit your usage limit.\n")
	status, _, e := classifyReviewInterruption(s.Root, &run, DispatchPlan{Config: a}, text, errors.New("exit 1"), nil)
	if e != nil || status != ReviewRunInterrupted || run.Interruption == nil {
		t.Fatalf("the limit was not an interruption: %s %+v %v", status, run.Interruption, e)
	}
	if run.Interruption.ResetAt != "" {
		t.Fatalf("a time the agent quoted became the reset: %s", run.Interruption.ResetAt)
	}
}

// Batch round 14 of pose-codex-limit-reset-is-read, N2: a limit the profile
// matched still reads the decoded Codex event, whose JSON-escaped text the
// raw transcript does not show as a plain "try again at".
func TestAMatchedLimitReadsTheDecodedEvent(t *testing.T) {
	s := Store{Root: t.TempDir()}
	a := continuityAdapter()
	a.Limit.ResetPattern = ""
	a.Limit.ExitCodes = nil
	a.Limit.OutputPatterns = []string{`usage limit`}
	a.Events = DelegationEventsCodexJSONL
	run := ReviewRun{ExitCode: 1}
	text := []byte(`{"type":"thread.started","thread_id":"t-1"}` + "\n" + `{"type":"error","message":"You've hit your usage limit. Try again at\u002011:26 PM."}` + "\n")
	status, _, e := classifyReviewInterruption(s.Root, &run, DispatchPlan{Config: a}, text, errors.New("exit 1"), nil)
	if e != nil || status != ReviewRunInterrupted || run.Interruption == nil || run.Interruption.ResetAt == "" {
		t.Fatalf("the decoded event's reset was not read: %s %+v %v", status, run.Interruption, e)
	}
}

// Batch round 23, Reset7: a profile's limit marker past the display bound
// of an event's text still stops the run as a usage limit.
func TestALimitMarkerPastTheDisplayBoundIsRead(t *testing.T) {
	s := Store{Root: t.TempDir()}
	a := ReviewerAdapter{Command: []string{"codex"}, Vendor: "openai", Model: "m", Events: DelegationEventsCodexJSONL,
		Limit:   &ReviewerLimit{OutputPatterns: []string{`(?i)profile-marker: quota exhausted`}},
		Session: &ReviewerSession{Pattern: `"thread_id":"([^"]+)"`}, Resume: &ReviewerResume{Command: []string{"codex", "resume", "{session}"}}}
	filler := strings.Repeat("x", delegation.DelegationEventTextBytes+100)
	limited := `{"type":"thread.started","thread_id":"t-3"}
{"type":"turn.started"}
{"type":"error","message":"` + filler + ` profile-marker: quota exhausted"}
`
	run := ReviewRun{ExitCode: 1}
	status, _, err := classifyReviewInterruption(s.Root, &run, DispatchPlan{Config: a}, []byte(limited), errors.New("exit status 1"), nil)
	if err != nil || status != ReviewRunInterrupted || run.Interruption == nil || run.Interruption.Cause != "usage-limit" {
		t.Fatalf("Reset7: a marker past the bound was not read: %s %+v %v", status, run.Interruption, err)
	}
}

// Batch round 23, Claude8Dispute: a profile with its own limit patterns
// decides from them; a Codex failure whose wording merely mentions a rate
// limit stays a failure.
func TestAWordedRateLimitDoesNotOverruleTheProfilesPatterns(t *testing.T) {
	s := Store{Root: t.TempDir()}
	a := ReviewerAdapter{Command: []string{"codex"}, Vendor: "openai", Model: "m", Events: DelegationEventsCodexJSONL,
		Limit:   &ReviewerLimit{OutputPatterns: []string{`(?i)you've hit your usage limit`}},
		Session: &ReviewerSession{Pattern: `"thread_id":"([^"]+)"`}, Resume: &ReviewerResume{Command: []string{"codex", "resume", "{session}"}}}
	text := []byte(`{"type":"thread.started","thread_id":"t-1"}
{"type":"error","message":"upstream proxy: rate limit exceeded while fetching the model list"}
`)
	run := ReviewRun{ExitCode: 1}
	status, _, e := classifyReviewInterruption(s.Root, &run, DispatchPlan{Config: a}, text, errors.New("exit status 1"), nil)
	if e != nil || status != ReviewRunFailed {
		t.Fatalf("a worded rate limit overruled the profile's patterns: %s %+v %v", status, run.Interruption, e)
	}
}

// Batch round 24, N9-Generic: the shipped Claude profiles declare no limit
// patterns; a Claude failure whose result merely words a rate limit, with no
// rejected rate_limit_event, stays a failure (spec R1). A rejected event is a
// limit.
func TestAClaudeFailureWithoutARejectedEventStaysFailed(t *testing.T) {
	s := Store{Root: t.TempDir()}
	a := ReviewerAdapter{Command: []string{"claude"}, Vendor: "anthropic", Model: "m", Events: DelegationEventsClaudeStreamJSON,
		Session: &ReviewerSession{Pattern: `"session_id":"([^"]+)"`}, Resume: &ReviewerResume{Command: []string{"claude", "--resume", "{session}"}}}
	worded := []byte(`{"type":"system","subtype":"init","session_id":"s-1"}
{"type":"result","is_error":true,"result":"MCP server failed: rate limit exceeded on the tool registry"}
`)
	run := ReviewRun{ExitCode: 1}
	status, _, e := classifyReviewInterruption(s.Root, &run, DispatchPlan{Config: a}, worded, errors.New("exit status 1"), nil)
	if e != nil || status != ReviewRunFailed {
		t.Fatalf("a worded Claude failure was read as a usage limit: %s %+v %v", status, run.Interruption, e)
	}
	rejected := []byte(`{"type":"system","subtype":"init","session_id":"s-1"}
{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","resetsAt":4102444800}}
{"type":"result","is_error":true,"result":"Claude AI usage limit reached"}
`)
	run = ReviewRun{ExitCode: 1}
	status, _, e = classifyReviewInterruption(s.Root, &run, DispatchPlan{Config: a}, rejected, errors.New("exit status 1"), nil)
	if e != nil || status == ReviewRunFailed {
		t.Fatalf("a rejected rate_limit_event was not a usage limit: %s %+v %v", status, run.Interruption, e)
	}
}
