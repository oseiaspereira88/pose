package delegation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/core"
)

// ReviewInterruptionUnengaged is a run whose reviewer answered from the brief
// alone: no tool call and no draft. Its session is resumed once with
// ReviewUnengagedNudge (spec pose-review-resumes-an-unengaged-session R1).
const ReviewInterruptionUnengaged = "unengaged"

// ReviewInterruptionNoFinal is a run whose reviewer worked and ended its turn
// without a final message: the draft, if any, was left in a command's output
// the conclusion does not read (batch round 23). Its session is resumed with
// ReviewNoFinalNudge.
const ReviewInterruptionNoFinal = "no-final"

// reviewSessionPredecessor is the run whose session run continued: the run
// it resumes, or the previous round's run when its thread continued that
// round's session, verified by the session both record (batch round 31,
// N82). A cold round has none.
func reviewSessionPredecessor(byID map[string]ReviewRun, run ReviewRun) string {
	if run.Resumes != "" {
		return run.Resumes
	}
	if run.Thread.Continued() && run.Thread.From != "" && run.SessionDigest != "" {
		if from, ok := byID[run.Thread.From]; ok && from.SessionDigest == run.SessionDigest {
			return run.Thread.From
		}
	}
	return ""
}

type ReviewInterruption struct {
	Cause     string `json:"cause"`
	Resumable bool   `json:"resumable"`
	ResetAt   string `json:"reset_at,omitempty"`
}

// InterruptionInput is what deciding how a run stopped needs to know about the
// dispatch, and the two things it asks of its caller.
type InterruptionInput struct {
	Config ReviewerAdapter
	// Task is set for a task, whose direct answer is a completed run.
	Task bool
	// Session is the session the run continued, if it continued one.
	Session       string
	ExtraChannels []string
	// SaveSession keeps a captured session private and returns its digest.
	SaveSession func(session string) (string, error)
	// DraftAttempted reports whether an answer carries a review draft.
	DraftAttempted func(output string) bool
}

func ClassifyInterruption(run *ReviewRun, plan InterruptionInput, transcript []byte, runErr, ctxErr error) (string, string, error) {
	// Inspect both supported output channels before any public publication.
	channels := append([]string{string(transcript), run.Output}, plan.ExtraChannels...)
	sessionChannels := make([]string, 0, len(channels))
	for _, channel := range channels {
		canonical, err := CanonicalDelegationSessionChannel(plan.Config.Events, SessionPattern(plan.Config), channel)
		if err != nil {
			return "", "", err
		}
		sessionChannels = append(sessionChannels, canonical)
	}
	value, e := captureReviewChannels(SessionPattern(plan.Config), sessionChannels...)
	if e != nil {
		return "", "", e
	}
	if value != "" && plan.Session != "" && value != plan.Session {
		return "", "", fmt.Errorf("adapter changed the captured session")
	}
	if value == "" {
		value = plan.Session
	}
	if value != "" {
		run.SessionForRedaction = value
		run.SessionDigest, e = plan.SaveSession(value)
		if e != nil {
			return "", "", e
		}
	}
	cause := ""
	if ctxErr != nil {
		cause = "timeout"
		if errors.Is(ctxErr, context.Canceled) {
			cause = "cancelled"
		}
	} else if runErr != nil && run.ExitCode < 0 {
		cause = "process-lost"
	}
	limit := false
	// The lines the profile's limit patterns matched: the vendor's own
	// diagnostic, the only text a reset is read from (batch round 14, N1).
	var limitLines []string
	if p := plan.Config.Limit; p != nil {
		for _, code := range p.ExitCodes {
			if code == run.ExitCode {
				limit = true
			}
		}
		patternChannels := vendorLimitChannels(plan, transcript, channels)
		// A line is kept once however many matches it holds, so the work
		// grows with the text, not with matches times lines (batch round
		// 15, codex-limit-reset N9).
		for _, pattern := range p.OutputPatterns {
			re := regexp.MustCompile(pattern)
			for _, channel := range patternChannels {
				covered := -1
				for _, loc := range re.FindAllStringIndex(channel, -1) {
					limit = true
					if loc[0] < covered {
						continue
					}
					line := enclosingLines(channel, loc[0], loc[1])
					covered = strings.LastIndexByte(channel[:loc[0]], '\n') + 1 + len(line)
					limitLines = append(limitLines, line)
				}
			}
		}
	}
	// A failed command whose own event stream reports a rejected usage
	// limit was interrupted by it, whether or not the profile declares limit
	// patterns: the Claude stream says so in a rate_limit_event, which the
	// event parser already reads (the Claude profiles declare none).
	// A limit the profile already matched still has its decoded event read,
	// whose reset is the vendor's own (batch round 14, N2).
	eventReset := ""
	if (limit || runErr != nil) && plan.Config.Events != "" {
		for _, event := range UnboundedVendorEvents(plan.Config.Events, transcript) {
			// A profile that declares its own limit patterns decides from
			// them: a failure whose wording merely mentions a rate limit is
			// not a limit unless the vendor's limit event says so (batch
			// round 23, Claude8Dispute). Without patterns, the wording is
			// the only signal and stays one — except on the Claude stream,
			// whose rejected rate_limit_event is the limit signal: a Claude
			// failure without one stays a failure (spec R1; batch round 24,
			// N9-Generic).
			worded := plan.Config.Limit == nil && plan.Config.Events != DelegationEventsClaudeStreamJSON
			if event.Kind == DelegationEventUsageLimit && (limit || event.Structured || worded) {
				limit = true
				if eventReset == "" {
					eventReset = event.ResetAt
				}
			}
		}
	}
	if limit {
		cause = "usage-limit"
	}
	// A reviewer that answered without one tool call and without a draft
	// did not review: its session is resumed, not concluded (spec
	// pose-review-resumes-an-unengaged-session R1).
	// The answer is the one the dispatch selected: a file or the stream's
	// final message is a final answer, a transcript tail is not (batch round
	// 28, N51).
	// The selection is the dispatch's own, recorded whether or not the
	// policy asks for provenance (batch round 31, N81).
	selected := ""
	source := run.AnswerSource
	if source == "" && run.Provenance != nil {
		source = run.Provenance.OutputSource
	}
	if source == "file" || source == "stream-final" {
		selected = run.Output
	}
	if plan.Task {
		// A task that answered directly completed (N71).
	} else if cause == "" && runErr == nil && UnengagedReviewRun(plan, transcript, selected) {
		cause = ReviewInterruptionUnengaged
	} else if cause == "" && runErr == nil && NoFinalReviewRun(plan, transcript, selected) {
		cause = ReviewInterruptionNoFinal
	}
	supervisorCause := cause
	if cause == "" {
		if runErr != nil {
			return ReviewRunFailed, "the reviewer command failed: " + runErr.Error(), nil
		}
		return "", "", nil
	}
	// Without any continuity declaration, interruption classification is unknown.
	if plan.Config.Limit == nil && plan.Config.Session == nil && plan.Config.Resume == nil {
		cause = "unknown"
	}
	interruption := &ReviewInterruption{Cause: cause, Resumable: run.SessionDigest != "" && plan.Config.Resume != nil && len(plan.Config.Resume.Command) > 0}
	if cause == "usage-limit" {
		reset, e := captureReviewChannels(ResetPattern(plan.Config), channels...)
		if e != nil {
			return "", "", e
		}
		if reset == "" {
			reset = eventReset
		}
		// A limit the profile's patterns found still says when it ends in
		// its own text ("try again at 11:26 PM"): read it from the channels
		// the run kept (spec pose-codex-limit-reset-is-read R3).
		// Without a pattern match (a limit known by its exit code or event),
		// the vendor's channels are read from their last line back: its
		// notice ends the output, after anything the agent said.
		if len(limitLines) == 0 {
			for _, channel := range vendorLimitChannels(plan, transcript, channels) {
				lines := strings.Split(channel, "\n")
				for i := len(lines) - 1; i >= 0; i-- {
					limitLines = append(limitLines, lines[i])
				}
			}
		}
		if reset == "" {
			for _, line := range limitLines {
				if at, ok := RetryAtFromText(line, core.SystemClock().Now()); ok {
					reset = at.UTC().Format(time.RFC3339Nano)
					break
				}
			}
		}
		if reset != "" {
			t, e := time.Parse(time.RFC3339Nano, reset)
			if e != nil {
				return "", "", fmt.Errorf("adapter reset instant is not RFC3339")
			}
			interruption.ResetAt = t.UTC().Format(time.RFC3339Nano)
		}
	}
	run.Interruption = interruption
	return ReviewRunInterrupted, "review interrupted: " + cause + " (supervisor: " + supervisorCause + ")", nil
}

// captureReviewChannels captures pattern on each channel as it was written,
// never on a concatenation, and reconciles the values: every channel that
// names one names the same.
func captureReviewChannels(pattern string, channels ...string) (string, error) {
	found := ""
	for _, channel := range channels {
		value, e := CaptureReviewValue(pattern, channel)
		if e != nil {
			return "", e
		}
		if value == "" {
			continue
		}
		if found != "" && value != found {
			return "", fmt.Errorf("conflicting adapter capture channels")
		}
		found = value
	}
	return found, nil
}

// vendorLimitChannels is the text a limit pattern is matched against. For a
// structured stream it is what the vendor itself says: its error and limit
// events and the lines outside the stream's JSON. The output of the
// commands the agent ran and the agent's own messages are excluded: a
// review of limit handling reads and quotes the vendor's limit wording, and
// was taken for a limit itself (batch round 14, a completed run with exit 0).
func vendorLimitChannels(plan InterruptionInput, transcript []byte, channels []string) []string {
	if plan.Config.Events == "" || plan.Config.Events == DelegationEventsPlain {
		return channels
	}
	events := UnboundedVendorEvents(plan.Config.Events, transcript)
	if len(events) == 0 {
		return channels
	}
	var vendor []string
	for _, e := range events {
		if e.Kind == DelegationEventError || e.Kind == DelegationEventUsageLimit {
			vendor = append(vendor, e.Text)
		}
	}
	for _, line := range strings.Split(string(transcript), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" && !json.Valid([]byte(trimmed)) {
			vendor = append(vendor, line)
		}
	}
	out := []string{strings.Join(vendor, "\n")}
	return append(out, plan.ExtraChannels...)
}

// enclosingLines is the text of every line the span [start, end) touches.
func enclosingLines(text string, start, end int) string {
	// A span that ends with a line's newline touches that line only, not
	// the next one (batch round 15, codex-limit-reset N11).
	if end > start && text[end-1] == '\n' {
		end--
	}
	from := strings.LastIndexByte(text[:start], '\n') + 1
	to := strings.IndexByte(text[end:], '\n')
	if to < 0 {
		return text[from:]
	}
	return text[from : end+to]
}

// unengagedReviewRun reports whether the run's normalized events show an
// answer with no tool call, and its output holds no draft. A run whose
// events cannot be normalized, or that has none, is never unengaged.
// noFinalReviewRun reports whether the run's events show a reviewer that ran
// tools and ended without a final message, and its output holds no draft.
func NoFinalReviewRun(plan InterruptionInput, transcript []byte, output string) bool {
	if plan.Config.Events == "" || plan.Config.Events == DelegationEventsPlain || plan.Config.Resume == nil || len(plan.Config.Resume.Command) == 0 {
		return false
	}
	// A selected final answer, from the output file or the stream, is a
	// final message whichever source it came from (batch round 28, N51).
	if plan.DraftAttempted(output) || strings.TrimSpace(output) != "" || strings.TrimSpace(DelegationStreamFinal(plan.Config.Events, transcript)) != "" {
		return false
	}
	// Only a stream read whole, with positive evidence of the reviewer's
	// work, is asked only for its final message: a startup-only or
	// unreadable stream is not told the review was done (batch round 24,
	// Nudge-NoFinal).
	if !DelegationStreamDecodes(transcript) {
		return false
	}
	worked := false
	for _, e := range NormalizeDelegationEvents(plan.Config.Events, transcript, "") {
		switch e.Kind {
		case DelegationEventError, DelegationEventUsageLimit:
			return false
		case DelegationEventToolCall, DelegationEventToolOutput:
			worked = true
		}
	}
	return worked
}

func UnengagedReviewRun(plan InterruptionInput, transcript []byte, output string) bool {
	// A plain stream shows only the final message: it is no evidence that no
	// tool ran (batch round 26, retries N401).
	if plan.Config.Events == "" || plan.Config.Events == DelegationEventsPlain || plan.Config.Resume == nil || len(plan.Config.Resume.Command) == 0 {
		return false
	}
	if plan.DraftAttempted(output) {
		return false
	}
	// No tool call is inferred from a stream with an unreadable event
	// (batch round 24, Nudge-R1-Events), nor from one whose events the
	// configured format does not decode (batch round 34, retries Format12).
	if !DelegationStreamDecodes(transcript) || !DelegationStreamHasEventOf(plan.Config.Events, transcript) {
		return false
	}
	// The events are read with the structured final answer the run records,
	// so a result-only answer counts as one (batch round 26, N33).
	// The final answer is the output the run captured, which the dispatch
	// publishes in place of the stream's own when there is one (batch round
	// 27, N41); an empty message or answer is no answer (N44).
	final := output
	if strings.TrimSpace(final) == "" {
		final = DelegationStreamFinal(plan.Config.Events, transcript)
	}
	answered := false
	for _, e := range NormalizeDelegationEvents(plan.Config.Events, transcript, final) {
		switch e.Kind {
		case DelegationEventToolCall, DelegationEventToolOutput, DelegationEventError, DelegationEventUsageLimit:
			// A tool that ran, or an error, is not an answer from the
			// brief alone.
			return false
		case DelegationEventFinal, DelegationEventMessage:
			answered = answered || strings.TrimSpace(e.Text) != ""
		}
	}
	return answered
}
