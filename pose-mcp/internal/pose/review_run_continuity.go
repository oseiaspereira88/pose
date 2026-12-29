package pose

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// All vendor recognition is explicit policy; the engine has no vendor vocabulary.
type ReviewerLimit struct {
	ExitCodes      []int    `json:"exit_codes,omitempty"`
	OutputPatterns []string `json:"output_patterns,omitempty"`
	ResetPattern   string   `json:"reset_pattern,omitempty"`
}
type ReviewerSession struct {
	Pattern string `json:"pattern"`
}
type ReviewerResume struct {
	Command []string `json:"command"`
	// Commands resumes a task with the access it ran with (spec
	// pose-delegation-task R8); Command is the read access's.
	Commands    map[string][]string `json:"commands,omitempty"`
	MaxResumes  int                 `json:"max_resumes,omitempty"`
	MaxWallTime string              `json:"max_wall_time,omitempty"`
}

// ReviewInterruptionUnengaged is a run whose reviewer answered from the brief
// alone: no tool call and no draft. Its session is resumed once with
// ReviewUnengagedNudge (spec pose-review-resumes-an-unengaged-session R1).
const ReviewInterruptionUnengaged = "unengaged"

// ReviewInterruptionNoFinal is a run whose reviewer worked and ended its turn
// without a final message: the draft, if any, was left in a command's output
// the conclusion does not read (batch round 23). Its session is resumed with
// ReviewNoFinalNudge.
const ReviewInterruptionNoFinal = "no-final"

// ErrNudgedSessionExhausted refuses to resume a session that was nudged and
// still did not engage or answer.
var ErrNudgedSessionExhausted = errors.New("the nudged session did not engage")

// ReviewNoFinalNudge opens the brief a resumed no-final session receives.
const ReviewNoFinalNudge = "# Send the final message\n\nYour previous turn ended without a final message: whatever you printed inside a command's output is not read as your answer. Do not repeat the review. Send the review's final message now, as your answer: the decision line and the pose-draft block the brief below asks for.\n\n"

// reviewResumeNudge is the text that opens the brief of a resumed run
// stopped for cause, or "".
// ReviewSessionNudged reports whether run's session already received the
// nudge: run or a run it resumes, along the chain of resumes, was nudged.
func ReviewSessionNudged(runs []ReviewRun, run ReviewRun) bool {
	byID := map[string]ReviewRun{}
	for _, r := range runs {
		byID[r.RunID] = r
	}
	seen := map[string]bool{}
	for current, ok := run, true; ok && !seen[current.RunID]; current, ok = byID[reviewSessionPredecessor(byID, current)] {
		if current.Nudged {
			return true
		}
		seen[current.RunID] = true
		if reviewSessionPredecessor(byID, current) == "" {
			break
		}
	}
	return false
}

// reviewSessionPredecessor is the run whose session run continued: the run
// it resumes, or the previous round's run when its thread continued that
// round's session, verified by the session both record (batch round 31,
// N82). A cold round has none.
func reviewSessionPredecessor(byID map[string]ReviewRun, run ReviewRun) string {
	if run.Resumes != "" {
		return run.Resumes
	}
	if run.Thread.continued() && run.Thread.From != "" && run.SessionDigest != "" {
		if from, ok := byID[run.Thread.From]; ok && from.SessionDigest == run.SessionDigest {
			return run.Thread.From
		}
	}
	return ""
}

func reviewResumeNudge(cause string) string {
	switch cause {
	case ReviewInterruptionUnengaged:
		return ReviewUnengagedNudge
	case ReviewInterruptionNoFinal:
		return ReviewNoFinalNudge
	}
	return ""
}

// ReviewUnengagedNudge opens the brief a resumed unengaged session receives.
const ReviewUnengagedNudge = "# Continue the review\n\nYour previous answer ended the turn without inspecting anything. Nothing blocks the review: the sandbox permits reading the repository and running the read-only checks, and the brief below asks you to read the code and run the tests you need, judging each criterion with your own evidence. Not having verified something yet is a reason to verify it, not to stop. Start the review now, following the brief, and end with the pose-draft block it asks for.\n\n"

type ReviewInterruption struct {
	Cause     string `json:"cause"`
	Resumable bool   `json:"resumable"`
	ResetAt   string `json:"reset_at,omitempty"`
}

const reviewContinuationsDir = ".pose/review-continuations"
const reviewPrivateDir = ".pose/review-private"

type reviewContinuation struct {
	SchemaVersion     int    `json:"schema_version"`
	Predecessor       string `json:"predecessor"`
	AttemptID         string `json:"attempt_id"`
	PredecessorDigest string `json:"predecessor_digest"`
	ClaimedAt         string `json:"claimed_at"`
	Nonce             string `json:"nonce"`
}

func validateContinuityAdapter(a ReviewerAdapter) error {
	patterns := []string{}
	if a.Timeout != "" {
		d, e := time.ParseDuration(a.Timeout)
		if e != nil || d <= 0 {
			return fmt.Errorf("timeout must be positive")
		}
	}
	if a.Limit != nil {
		patterns = append(patterns, a.Limit.OutputPatterns...)
		if a.Limit.ResetPattern != "" {
			patterns = append(patterns, a.Limit.ResetPattern)
		}
	}
	if a.Session != nil {
		if a.Session.Pattern == "" {
			return fmt.Errorf("session needs a capture pattern")
		}
		patterns = append(patterns, a.Session.Pattern)
	}
	for _, p := range patterns {
		if len(p) > 4096 {
			return fmt.Errorf("recognition pattern exceeds bound")
		}
		if _, e := regexp.Compile(p); e != nil {
			return e
		}
	}
	for _, p := range []string{sessionPattern(a), resetPattern(a)} {
		if p != "" && regexp.MustCompile(p).NumSubexp() != 1 {
			return fmt.Errorf("session/reset pattern needs exactly one capture group")
		}
	}
	if a.Resume != nil {
		// A resume declares the read command, the commands per access a task
		// resumes with (spec pose-delegation-task D3), or both.
		commands := [][]string{}
		if len(a.Resume.Command) > 0 {
			commands = append(commands, a.Resume.Command)
		}
		for _, argv := range a.Resume.Commands {
			commands = append(commands, argv)
		}
		if len(commands) == 0 || a.Resume.MaxResumes < 0 || a.Resume.MaxResumes > 100 {
			return fmt.Errorf("resume needs command and bounded nonnegative max_resumes")
		}
		for _, command := range commands {
			hasSession := false
			for i, arg := range command {
				if arg == "{session}" {
					if i == 0 || i > 0 && (command[i-1] == "-c" || command[i-1] == "-e" || command[i-1] == "--eval" || command[i-1] == "--command") {
						return fmt.Errorf("session reference cannot be executable code")
					}
					hasSession = true
				} else if strings.Contains(arg, "{session}") {
					return fmt.Errorf("{session} must be a separate argv element, never interpolated into code")
				}
			}
			if !hasSession {
				return fmt.Errorf("resume command needs {session}")
			}
		}
		if a.Session == nil {
			return fmt.Errorf("resume needs session declaration")
		}
		if a.Resume.MaxWallTime != "" {
			d, e := time.ParseDuration(a.Resume.MaxWallTime)
			if e != nil || d <= 0 {
				return fmt.Errorf("resume max_wall_time must be positive")
			}
		}
	}
	return nil
}
func sessionPattern(a ReviewerAdapter) string {
	if a.Session != nil {
		return a.Session.Pattern
	}
	return ""
}
func resetPattern(a ReviewerAdapter) string {
	if a.Limit != nil {
		return a.Limit.ResetPattern
	}
	return ""
}
func captureReviewValue(pattern, text string) (string, error) {
	if pattern == "" {
		return "", nil
	}
	r, e := regexp.Compile(pattern)
	if e != nil {
		return "", e
	}
	matches := r.FindAllStringSubmatch(text, 3)
	if len(matches) == 0 {
		return "", nil
	}
	if len(matches) != 1 || len(matches[0]) != 2 {
		return "", fmt.Errorf("ambiguous adapter capture")
	}
	value := matches[0][1]
	if len(value) == 0 || len(value) > 2048 || strings.ContainsAny(value, "\x00\r\n") {
		return "", fmt.Errorf("adapter capture is not a bounded reference")
	}
	return value, nil
}
func saveReviewSession(root string, value string) (string, error) {
	if len(value) == 0 || len(value) > 2048 || !privateReviewUntracked(root) {
		return "", errReviewPrivate
	}
	dir, err := openPrivateReviewRoot(root, true)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	digest := digestBytes([]byte(value))
	_, err = privateReviewSession(dir, strings.TrimPrefix(digest, "sha256:")+".session", []byte(value))
	if err != nil {
		return "", err
	}
	return digest, nil
}
func readReviewSession(root string, digest string) (string, error) {
	if len(digest) != 71 || !strings.HasPrefix(digest, "sha256:") || !isLowerHex(digest[7:]) {
		return "", fmt.Errorf("invalid session digest")
	}
	if !privateReviewUntracked(root) {
		return "", errReviewPrivate
	}
	dir, err := openPrivateReviewRoot(root, false)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	raw, err := privateReviewSession(dir, digest[7:]+".session", nil)
	if err != nil {
		return "", err
	}
	if digestBytes(raw) != digest || len(raw) == 0 || len(raw) > 2048 {
		return "", fmt.Errorf("private session digest differs")
	}
	return string(raw), nil
}
func classifyReviewInterruption(projectRoot string, run *ReviewRun, plan DispatchPlan, transcript []byte, runErr, ctxErr error) (string, string, error) {
	// Inspect both supported output channels before any public publication.
	channels := append([]string{string(transcript), run.Output}, plan.extraChannels...)
	sessionChannels := make([]string, 0, len(channels))
	for _, channel := range channels {
		canonical, err := canonicalDelegationSessionChannel(plan.Config.Events, sessionPattern(plan.Config), channel)
		if err != nil {
			return "", "", err
		}
		sessionChannels = append(sessionChannels, canonical)
	}
	value, e := captureReviewChannels(sessionPattern(plan.Config), sessionChannels...)
	if e != nil {
		return "", "", e
	}
	if value != "" && plan.session != "" && value != plan.session {
		return "", "", fmt.Errorf("adapter changed the captured session")
	}
	if value == "" {
		value = plan.session
	}
	if value != "" {
		run.sessionForRedaction = value
		run.SessionDigest, e = saveReviewSession(projectRoot, value)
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
		for _, event := range unboundedVendorEvents(plan.Config.Events, transcript) {
			// A profile that declares its own limit patterns decides from
			// them: a failure whose wording merely mentions a rate limit is
			// not a limit unless the vendor's limit event says so (batch
			// round 23, Claude8Dispute). Without patterns, the wording is
			// the only signal and stays one — except on the Claude stream,
			// whose rejected rate_limit_event is the limit signal: a Claude
			// failure without one stays a failure (spec R1; batch round 24,
			// N9-Generic).
			worded := plan.Config.Limit == nil && plan.Config.Events != DelegationEventsClaudeStreamJSON
			if event.Kind == DelegationEventUsageLimit && (limit || event.structured || worded) {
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
	source := run.answerSource
	if source == "" && run.Provenance != nil {
		source = run.Provenance.OutputSource
	}
	if source == "file" || source == "stream-final" {
		selected = run.Output
	}
	if plan.task {
		// A task that answered directly completed (N71).
	} else if cause == "" && runErr == nil && unengagedReviewRun(plan, transcript, selected) {
		cause = ReviewInterruptionUnengaged
	} else if cause == "" && runErr == nil && noFinalReviewRun(plan, transcript, selected) {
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
		reset, e := captureReviewChannels(resetPattern(plan.Config), channels...)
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
				if at, ok := retryAtFromText(line, engineEffects().Now()); ok {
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
func validateContinuityRun(r ReviewRun) error {
	if r.Status == ReviewRunInterrupted {
		if r.Interruption == nil {
			return fmt.Errorf("interrupted run has no cause")
		}
		switch r.Interruption.Cause {
		case "usage-limit", "timeout", "process-lost", "cancelled", "unknown", ReviewInterruptionUnengaged, ReviewInterruptionNoFinal:
		default:
			return fmt.Errorf("invalid interruption cause")
		}
		if r.Interruption.ResetAt != "" {
			if _, e := time.Parse(time.RFC3339Nano, r.Interruption.ResetAt); e != nil {
				return e
			}
		}
		if r.Interruption.Resumable && (r.SessionDigest == "" || r.TreeDigest == "" || r.AttemptID == "") {
			return fmt.Errorf("resumable run lacks bound evidence")
		}
		if r.PartialDigest != digestBytes([]byte(r.Output)) {
			return fmt.Errorf("partial draft digest differs")
		}
	} else if r.Interruption != nil {
		return fmt.Errorf("terminal run contains interruption metadata")
	}
	return nil
}
func continuationPath(run string, result bool) string {
	suffix := ".json"
	if result {
		suffix = ".result.json"
	}
	return filepath.ToSlash(filepath.Join(reviewContinuationsDir, run+suffix))
}
func claimReviewContinuation(root string, r ReviewRun, at time.Time) error {
	raw, _ := json.Marshal(r)
	// Clear reader-only fields before deriving the predecessor digest.
	r.Path, r.SupersededBy = "", ""
	raw, _ = json.Marshal(r)
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	return publishLedgerJSON(root, continuationPath(r.RunID, false), reviewContinuation{1, r.RunID, r.AttemptID, digestBytes(raw), at.UTC().Format(time.RFC3339Nano), hex.EncodeToString(nonce)})
}
func finishReviewContinuation(root string, r ReviewRun) error {
	raw, _ := json.Marshal(r)
	receipt := reviewAttemptReceipt{1, r.AttemptID, r.RunID, digestBytes(raw)}
	return publishLedgerJSON(root, continuationPath(r.continues(), true), receipt)
}
func existingReviewContinuation(root string, r ReviewRun, runs []ReviewRun) (*ReviewRun, error) {
	var claim reviewContinuation
	e := readLedgerJSON(filepath.Join(root, continuationPath(r.RunID, false)), &claim)
	if errors.Is(e, os.ErrNotExist) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	copy := r
	copy.Path, copy.SupersededBy = "", ""
	raw, _ := json.Marshal(copy)
	if claim.SchemaVersion != 1 || claim.Predecessor != r.RunID || claim.AttemptID != r.AttemptID || claim.PredecessorDigest != digestBytes(raw) {
		return nil, fmt.Errorf("continuation predecessor changed")
	}
	var receipt reviewAttemptReceipt
	if e = readLedgerJSON(filepath.Join(root, continuationPath(r.RunID, true)), &receipt); e != nil {
		return nil, &PendingReviewContinuation{ID: "resume-of:" + r.RunID, Predecessor: r.RunID, AttemptID: r.AttemptID}
	}
	for _, next := range runs {
		if next.RunID == receipt.RunID {
			copy := next
			copy.Path, copy.SupersededBy = "", ""
			raw, _ := json.Marshal(copy)
			if receipt.SchemaVersion != 1 || receipt.AttemptID != r.AttemptID || next.AttemptID != r.AttemptID || next.continues() != r.RunID || receipt.RunDigest != digestBytes(raw) {
				return nil, fmt.Errorf("invalid continuation receipt")
			}
			return &next, nil
		}
	}
	return nil, fmt.Errorf("continuation result is missing")
}

// PlanReviewResume validates original evidence, policy and all accumulated budgets.
// ErrCrossScopeContinuation classifies a resume refused because the run
// continued the session of an earlier member of its review group.
var ErrCrossScopeContinuation = errors.New("cross-scope continuation")

func (s Store) PlanReviewResume(id string) (DispatchPlan, error) {
	return s.PlanReviewResumeContext(context.Background(), id)
}

// PlanReviewResumeContext is PlanReviewResume whose wait for another resume's
// claim ends with ctx (spec pose-residuals-after-2026-11-28 R2).
func (s Store) PlanReviewResumeContext(ctx context.Context, id string) (DispatchPlan, error) {
	runs, lost, e := ReviewRuns(s).ReadReviewRuns("")
	if e != nil {
		return DispatchPlan{}, e
	}
	if len(lost) > 0 {
		return DispatchPlan{}, fmt.Errorf("resume history incomplete: %v", lost)
	}
	var prior *ReviewRun
	for i := range runs {
		if runs[i].RunID == id {
			prior = &runs[i]
		}
	}
	if prior == nil {
		return DispatchPlan{}, fmt.Errorf("resume predecessor not found")
	}
	if prior.Status != ReviewRunInterrupted || prior.Interruption == nil || !prior.Interruption.Resumable {
		return DispatchPlan{}, fmt.Errorf("run is %s or not resumable", prior.Status)
	}
	if why := runTranscriptsFor(s).reviewRunTranscriptIntact(*prior); why != "" {
		return DispatchPlan{}, fmt.Errorf("resume: %s", why)
	}
	policy, _, e := ReviewSettingsFor(s).LoadReviewersPolicyFor(prior.Kind)
	if e != nil {
		return DispatchPlan{}, e
	}
	config, ok := policy.Adapters[prior.Adapter]
	if !ok || config.Resume == nil || len(config.Resume.Command) == 0 {
		return DispatchPlan{}, fmt.Errorf("resume adapter declaration missing")
	}
	brief, e := renderPriorRunBrief(s.renderReviewBriefPinned, *prior)
	if e != nil {
		return DispatchPlan{}, e
	}
	bundle, e := Evidence(s).LoadReviewBundle(prior.BundleID)
	if e != nil {
		return DispatchPlan{}, e
	}
	if brief.Digest != prior.BriefDigest || bundle.BundleDigest != prior.BundleDigest || !runCheckoutMatches(s.Root, bundle, prior.SealedCommit, prior.CheckoutBasis) {
		return DispatchPlan{}, fmt.Errorf("resume bundle or brief digest changed")
	}
	batchSection := reviewBatchSection(prior.CheckoutBasis, prior.SealedCommit, prior.BatchCommits, prior.BatchTouched, prior.BatchCommitsRange)
	brief.Text += batchSection
	// The nudge is given once per session: a session that already received
	// it is resumed with the brief alone, and the batch sends it to a new
	// session instead (Nudge-R2-History).
	nudge := ""
	if !ReviewSessionNudged(runs, *prior) {
		nudge = reviewResumeNudge(prior.Interruption.Cause)
	} else if cause := prior.Interruption.Cause; cause == ReviewInterruptionUnengaged || cause == ReviewInterruptionNoFinal {
		// A session the nudge did not engage is not resumed again: the same
		// session would answer the same way (spec
		// pose-review-resumes-an-unengaged-session D2; batch round 25, N2).
		return DispatchPlan{}, fmt.Errorf("%w: run %s ended %s after its session was nudged; dispatch a new session for its scope", ErrNudgedSessionExhausted, prior.RunID, cause)
	}
	brief.Text = nudge + brief.Text
	origin, e := dispatchWorktreeIdentity(s.Root)
	if e != nil {
		return DispatchPlan{}, e
	}
	if prior.Safety != nil && prior.Safety.Operation.Outcome != OutcomeCompleted {
		return DispatchPlan{}, fmt.Errorf("predecessor cleanup incomplete; refusing continuation beside possible orphan")
	}
	// A continuation is the same purpose as its run: a review resumed is
	// still a review, and its reviewer is given the engine's draft check
	// (POSE_REVIEW_CLI) as the first run was (spec
	// pose-review-continuation-keeps-its-purpose R1).
	plan := DispatchPlan{nudged: nudge != "", Purpose: continuedPurpose(*prior), Label: prior.Label, Lead: prior.Lead, predecessor: prior, notes: prior.BriefNotes, Reason: prior.Reason, PolicyDigest: prior.PolicyDigest, OriginWorktree: origin, Adapter: prior.Adapter, Config: config, Brief: brief, Bundle: bundle, SealedCommit: prior.SealedCommit,
		checkoutBasis: prior.CheckoutBasis, batchCommits: prior.BatchCommits, batchTouched: prior.BatchTouched, batchRange: prior.BatchCommitsRange, batchSection: batchSection, nudge: nudge}
	continuationRound(&plan, *prior, false)
	// Only the process running a review group continues the group's session
	// (D16): a member's first round that continued it is not resumed from
	// another process; it is reviewed again in a session of its own (review
	// round 13, resume-enters-group-session).
	if cross, cerr := crossScopeContinuation(ReviewRuns(s).reviewRunRecords, *prior); cerr != nil || cross {
		err := fmt.Errorf("pose: run %s continued the session of review group %s, which only the process running the group continues; review the scope again in a session of its own: pose delegate review %s --group %s --reason \"the group run was interrupted\"", prior.RunID, prior.Group, prior.Scope, prior.Group)
		// A proved cross-scope continuation is classified, so a batch seals
		// the scope again and reviews it in a group of its own (batch round
		// 23, R6BatchRecovery); a history that could not be read is not.
		if cerr == nil {
			err = fmt.Errorf("%w: %w", ErrCrossScopeContinuation, err)
		}
		return DispatchPlan{}, err
	}
	if e = dispatchOriginFor(s).checkDispatchOrigin(plan); e != nil {
		return DispatchPlan{}, e
	}
	existing, e := existingReviewContinuation(s.Root, *prior, runs)
	if e != nil {
		var pending *PendingReviewContinuation
		if errors.As(e, &pending) {
			plan.PendingContinuation = pending
			return plan, nil
		}
		return DispatchPlan{}, e
	}
	if existing != nil {
		if existing.HandsOffFrom == prior.RunID {
			return DispatchPlan{}, fmt.Errorf("pose: run %s was handed off to run %s; it is not resumed", prior.RunID, existing.RunID)
		}
		plan.Existing = existing
		return plan, nil
	}
	// Only a continuation still to start needs the attempt's runtime
	// directory free; a repeated resume returns the recorded one.
	if e = reviewRunRuntimeDirFree(runtimeSourceOf(*prior), "resume"); e != nil {
		// Another resume takes the directory just before its claim: a claim
		// that appears meanwhile makes this one pending (spec
		// pose-review-resume-runtime-dir-followups R1).
		existing, pending := awaitContinuationClaim(s.Root, ReviewRuns(s).ReadReviewRuns, ctx, *prior)
		if pending != nil {
			plan.PendingContinuation = pending
			return plan, nil
		}
		if err := ctx.Err(); err != nil && existing == nil {
			return DispatchPlan{}, err
		}
		if existing != nil {
			// Another continuation ended meanwhile: a resume is the answer,
			// a handoff refuses this resume (spec pose-review-resume-residuals
			// R1; review round 1, N1).
			if existing.HandsOffFrom == prior.RunID {
				return DispatchPlan{}, fmt.Errorf("pose: run %s was handed off to run %s; it is not resumed", prior.RunID, existing.RunID)
			}
			plan.Existing = existing
			return plan, nil
		}
		return DispatchPlan{}, e
	}
	// The attempt's budget, not this agent's: after a handoff the resumed
	// agent may declare another (spec pose-delegation-handoff R2).
	count, spent, limit, total, e := attemptContinuationBudget(runs, *prior, policy)
	if e != nil {
		return DispatchPlan{}, e
	}
	if count >= limit || spent >= total {
		return DispatchPlan{}, refusal(DelegationReasonBudgetExhausted, fmt.Errorf("resume budget exhausted: %d resumes, %s wall-clock", count, spent))
	}
	timeout := 60 * time.Minute
	if config.Timeout != "" {
		timeout, _ = time.ParseDuration(config.Timeout)
	}
	if total-spent < timeout {
		timeout = total - spent
	}
	plan.processTimeout = timeout
	// A continuation runs the same agent the attempt was routed to.
	plan.Routing = prior.Routing
	planImplementation(DelegationSettings{Root: s.Root}, &plan, prior.Lead)
	plan.provenance, e = prepareRunProvenance(s.Root, s.fsys(), plan, policy)
	if e != nil {
		return DispatchPlan{}, e
	}
	plan.session, e = readReviewSession(s.Root, prior.SessionDigest)
	if e != nil {
		return DispatchPlan{}, e
	}
	return plan, nil
}

// ReviewResumeDelay computes a bounded, non-polling wait; callers revalidate afterwards.
func ReviewResumeDelay(r ReviewRun, now time.Time, max time.Duration, jitter time.Duration) (time.Duration, error) {
	if r.Interruption == nil || r.Interruption.ResetAt == "" {
		return 0, fmt.Errorf("no recorded reset instant")
	}
	if max <= 0 || max > 24*time.Hour || jitter < 0 || jitter > time.Second {
		return 0, fmt.Errorf("wait bound must be positive and at most 24h; jitter at most 1s")
	}
	reset, e := time.Parse(time.RFC3339Nano, r.Interruption.ResetAt)
	if e != nil {
		return 0, e
	}
	delay := reset.Sub(now)
	if delay < 0 {
		delay = 0
	}
	delay += jitter
	if delay > max {
		return 0, fmt.Errorf("recorded reset exceeds maximum wait")
	}
	return delay, nil
}

// Continuation inventories use the same bounds as the attempt ledger. Pending
// claims are observable operations, not proof of a completed review.
//
// A read of one scope judges the continuations of its own runs: one whose
// run is kept with another scope's bundle is that scope's, and is judged
// where every run is read (spec pose-evidence-ledgers-keyed-by-scope R2).
func (s ReviewRunReader) reviewContinuationFindings(runs []ReviewRun, scope string) []string {
	files := s.files
	otherScope := func(id string) bool {
		if scope == "" {
			return false
		}
		keyed, ok, err := s.evidence.keyedRunByID(id)
		return err == nil && ok && keyed.Bundle.Scope != scope
	}
	entries, e := ledgerEntriesIn(files, s.root, reviewContinuationsDir)
	if e != nil {
		return []string{e.Error()}
	}
	byID := map[string]ReviewRun{}
	for _, r := range runs {
		byID[r.RunID] = r
	}
	claims := map[string]reviewContinuation{}
	receipts := map[string]reviewAttemptReceipt{}
	losses := []string{}
	budget := reviewInventory(s.files, s.transcripts.inventory)
	for _, entry := range entries {
		if IsPublisherStaging(entry.Name()) {
			continue
		}
		full := filepath.Join(InstancePath(s.root, reviewContinuationsDir), entry.Name())
		if id, _, _ := strings.Cut(entry.Name(), "."); otherScope(id) {
			continue
		}
		if strings.HasSuffix(entry.Name(), ".result.json") {
			var receipt reviewAttemptReceipt
			if e := readLedgerJSONBudgetIn(files, full, &receipt, budget); e != nil {
				losses = append(losses, e.Error())
				continue
			}
			receipts[strings.TrimSuffix(entry.Name(), ".result.json")] = receipt
		} else if strings.HasSuffix(entry.Name(), ".json") {
			var claim reviewContinuation
			if e := readLedgerJSONBudgetIn(files, full, &claim, budget); e != nil {
				losses = append(losses, e.Error())
				continue
			}
			id := strings.TrimSuffix(entry.Name(), ".json")
			prior, ok := byID[id]
			prior.Path, prior.SupersededBy = "", ""
			raw, _ := json.Marshal(prior)
			if !ok || claim.SchemaVersion != 1 || claim.Predecessor != id || claim.AttemptID != prior.AttemptID || claim.PredecessorDigest != digestBytes(raw) {
				losses = append(losses, "missing or rewritten continuation predecessor "+id)
				continue
			}
			if nonce, e := hex.DecodeString(claim.Nonce); e != nil || len(nonce) != 16 {
				losses = append(losses, "invalid continuation nonce")
				continue
			}
			if _, e := time.Parse(time.RFC3339Nano, claim.ClaimedAt); e != nil {
				losses = append(losses, "invalid continuation claim time")
				continue
			}
			claims[id] = claim
		} else {
			losses = append(losses, "unknown continuation artifact "+entry.Name())
		}
		if budget.exhausted() {
			losses = append(losses, "continuation inventory read budget exhausted")
			break
		}
	}
	for id, receipt := range receipts {
		claim, ok := claims[id]
		next, exists := byID[receipt.RunID]
		copy := next
		copy.Path, copy.SupersededBy = "", ""
		raw, _ := json.Marshal(copy)
		if !ok || !exists || receipt.SchemaVersion != 1 || receipt.AttemptID != claim.AttemptID || next.AttemptID != claim.AttemptID || next.continues() != id || receipt.RunDigest != digestBytes(raw) {
			losses = append(losses, "missing or conflicting continuation result "+id)
		}
	}
	children := map[string][]ReviewRun{}
	for _, r := range runs {
		if r.Resumes != "" && r.HandsOffFrom != "" {
			losses = append(losses, "invalid continuation chain "+r.RunID+": both a resume and a handoff")
		}
		if parentID := r.continues(); parentID != "" {
			prior, ok := byID[parentID]
			_, claimed := claims[parentID]
			same := ok && claimed && r.AttemptID == prior.AttemptID && r.BundleDigest == prior.BundleDigest && r.BriefDigest == prior.BriefDigest && r.SealedCommit == prior.SealedCommit
			if r.Resumes != "" {
				// A resume continues the same agent and session, of a resumable stop.
				same = same && prior.Status == ReviewRunInterrupted && prior.Interruption != nil && prior.Interruption.Resumable && r.Adapter == prior.Adapter && r.TreeDigest == prior.TreeDigest
			} else {
				// A handoff continues another agent, of any stop short of a conclusion.
				same = same && handoffable(prior) == "" && r.Adapter != prior.Adapter && r.HandoffDigest != "" && handoffRenderers[r.HandoffRenderer] != nil && (prior.TreeDigest == "" || r.TreeDigest == prior.TreeDigest)
			}
			if !same {
				losses = append(losses, "invalid continuation chain "+r.RunID)
			}
			if _, ok := receipts[parentID]; !ok {
				losses = append(losses, "missing continuation result receipt "+parentID)
			}
			children[parentID] = append(children[parentID], r)
		}
	}
	for id, group := range children {
		endpoints := 0
		for _, child := range group {
			if child.SupersededBy == "" {
				endpoints++
				continue
			}
			next, ok := byID[child.SupersededBy]
			if !ok || next.continues() != id || next.Supersedes != child.RunID {
				losses = append(losses, "invalid continuation supersession "+id)
			}
		}
		if endpoints != 1 {
			losses = append(losses, "multiple continuation endpoints "+id)
		}
	}
	return uniqueSorted(losses)
}

// PendingReviewInterruptions returns only the latest interrupted endpoint of each
// attempt; the public summaries deliberately contain no vendor session material.
func (s DelegationHistory) PendingReviewInterruptions() ([]ReviewRunSummary, []string) {
	return reviewInterruptedRuns(s.readRuns, false)
}

func (s DelegationHistory) ReviewInterruptedRuns() ([]ReviewRunSummary, []string) {
	return reviewInterruptedRuns(s.readRuns, true)
}

func reviewInterruptedRuns(readRuns reviewRunsReader, includeContinued bool) ([]ReviewRunSummary, []string) {
	runs, lost, e := readRuns("")
	if e != nil {
		lost = append(lost, e.Error())
	}
	continued := map[string]string{}
	for _, r := range runs {
		if r.continues() != "" {
			continued[r.continues()] = r.RunID
		}
	}
	out := []ReviewRunSummary{}
	for _, r := range runs {
		if r.Status == ReviewRunInterrupted && (includeContinued || continued[r.RunID] == "") {
			out = append(out, ReviewRunSummary{ResumedBy: continued[r.RunID], RunID: r.RunID, AttemptID: r.AttemptID, BundleID: r.BundleID, Adapter: r.Adapter, Status: r.Status, Partial: true, Interruption: r.Interruption, DraftDecision: "unknown", Assurance: "partial-draft-not-review"})
		}
	}
	return out, lost
}

// captureReviewChannels captures pattern on each channel as it was written,
// never on a concatenation, and reconciles the values: every channel that
// names one names the same.
func captureReviewChannels(pattern string, channels ...string) (string, error) {
	found := ""
	for _, channel := range channels {
		value, e := captureReviewValue(pattern, channel)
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

// PendingReviewContinuation identifies an existing reserved continuation without
// inventing a completed run or launching a second process after a crash.
type PendingReviewContinuation struct {
	ID          string `json:"id"`
	Predecessor string `json:"predecessor"`
	AttemptID   string `json:"attempt_id"`
}

func (p *PendingReviewContinuation) Error() string {
	return "continuation " + p.ID + " already reserved; result pending, no second process launched"
}

// continuedPurpose is the purpose a continuation of run carries: its own, or,
// for a review run recorded before runs named their purpose, review.
func continuedPurpose(run ReviewRun) string {
	if run.Purpose != "" {
		return run.Purpose
	}
	if run.Kind == ReviewBriefKindReview {
		return DelegationPurposeReview
	}
	return ""
}

// vendorLimitChannels is the text a limit pattern is matched against. For a
// structured stream it is what the vendor itself says: its error and limit
// events and the lines outside the stream's JSON. The output of the
// commands the agent ran and the agent's own messages are excluded: a
// review of limit handling reads and quotes the vendor's limit wording, and
// was taken for a limit itself (batch round 14, a completed run with exit 0).
func vendorLimitChannels(plan DispatchPlan, transcript []byte, channels []string) []string {
	if plan.Config.Events == "" || plan.Config.Events == DelegationEventsPlain {
		return channels
	}
	events := unboundedVendorEvents(plan.Config.Events, transcript)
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
	return append(out, plan.extraChannels...)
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
func noFinalReviewRun(plan DispatchPlan, transcript []byte, output string) bool {
	if plan.Config.Events == "" || plan.Config.Events == DelegationEventsPlain || plan.Config.Resume == nil || len(plan.Config.Resume.Command) == 0 {
		return false
	}
	// A selected final answer, from the output file or the stream, is a
	// final message whichever source it came from (batch round 28, N51).
	if reviewDraftAttempted(output) || strings.TrimSpace(output) != "" || strings.TrimSpace(DelegationStreamFinal(plan.Config.Events, transcript)) != "" {
		return false
	}
	// Only a stream read whole, with positive evidence of the reviewer's
	// work, is asked only for its final message: a startup-only or
	// unreadable stream is not told the review was done (batch round 24,
	// Nudge-NoFinal).
	if !delegationStreamDecodes(transcript) {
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

// reviewDraftAttempted reports whether output carries a pose-draft block or
// an attempt at one, as ParseReviewDraft recognizes it: a message that only
// mentions the marker is no draft (batch round 26, N31).
func reviewDraftAttempted(output string) bool {
	draft, err := ParseReviewDraft(output)
	return draft != nil || err != nil
}

func unengagedReviewRun(plan DispatchPlan, transcript []byte, output string) bool {
	// A plain stream shows only the final message: it is no evidence that no
	// tool ran (batch round 26, retries N401).
	if plan.Config.Events == "" || plan.Config.Events == DelegationEventsPlain || plan.Config.Resume == nil || len(plan.Config.Resume.Command) == 0 {
		return false
	}
	if reviewDraftAttempted(output) {
		return false
	}
	// No tool call is inferred from a stream with an unreadable event
	// (batch round 24, Nudge-R1-Events), nor from one whose events the
	// configured format does not decode (batch round 34, retries Format12).
	if !delegationStreamDecodes(transcript) || !delegationStreamHasEventOf(plan.Config.Events, transcript) {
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
