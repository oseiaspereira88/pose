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
	"strings"
	"time"

	"github.com/harne8/pose-mcp/internal/delegation"
)

// ErrNudgedSessionExhausted refuses to resume a session that was nudged and
// still did not engage or answer.
var ErrNudgedSessionExhausted = errors.New("the nudged session did not engage")

// ReviewNoFinalNudge opens the brief a resumed no-final session receives.
const ReviewNoFinalNudge = "# Send the final message\n\nYour previous turn ended without a final message: whatever you printed inside a command's output is not read as your answer. Do not repeat the review. Send the review's final message now, as your answer: the decision line and the pose-draft block the brief below asks for.\n\n"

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
	return publishLedgerJSON(root, continuationPath(r.Continues(), true), receipt)
}
func existingReviewContinuation(root string, r ReviewRun, runs []ReviewRun) (*ReviewRun, error) {
	var claim reviewContinuation
	e := readLedgerJSON(InstancePath(root, continuationPath(r.RunID, false)), &claim)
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
	if e = readLedgerJSON(InstancePath(root, continuationPath(r.RunID, true)), &receipt); e != nil {
		return nil, &PendingReviewContinuation{ID: "resume-of:" + r.RunID, Predecessor: r.RunID, AttemptID: r.AttemptID}
	}
	for _, next := range runs {
		if next.RunID == receipt.RunID {
			copy := next
			copy.Path, copy.SupersededBy = "", ""
			raw, _ := json.Marshal(copy)
			if receipt.SchemaVersion != 1 || receipt.AttemptID != r.AttemptID || next.AttemptID != r.AttemptID || next.Continues() != r.RunID || receipt.RunDigest != digestBytes(raw) {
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

func (s DispatchPlanner) PlanReviewResume(id string) (DispatchPlan, error) {
	return s.PlanReviewResumeContext(context.Background(), id)
}

// PlanReviewResumeContext is PlanReviewResume whose wait for another resume's
// claim ends with ctx (spec pose-residuals-after-2026-11-28 R2).
func (s DispatchPlanner) PlanReviewResumeContext(ctx context.Context, id string) (DispatchPlan, error) {
	runs, lost, e := s.runs.ReadReviewRuns("")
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
	if why := s.transcript(*prior); why != "" {
		return DispatchPlan{}, fmt.Errorf("resume: %s", why)
	}
	policy, _, e := s.reviewers(prior.Kind)
	if e != nil {
		return DispatchPlan{}, e
	}
	config, ok := policy.Adapters[prior.Adapter]
	if !ok || config.Resume == nil || len(config.Resume.Command) == 0 {
		return DispatchPlan{}, fmt.Errorf("resume adapter declaration missing")
	}
	brief, e := renderPriorRunBrief(s.pinned, *prior)
	if e != nil {
		return DispatchPlan{}, e
	}
	bundle, e := s.bundle(prior.BundleID)
	if e != nil {
		return DispatchPlan{}, e
	}
	if brief.Digest != prior.BriefDigest || bundle.BundleDigest != prior.BundleDigest || !runCheckoutMatches(s.root, bundle, prior.SealedCommit, prior.CheckoutBasis) {
		return DispatchPlan{}, fmt.Errorf("resume bundle or brief digest changed")
	}
	batchSection := reviewBatchSection(prior.CheckoutBasis, prior.SealedCommit, prior.BatchCommits, prior.BatchTouched, prior.BatchCommitsRange)
	brief.Text += batchSection
	// The nudge is given once per session: a session that already received
	// it is resumed with the brief alone, and the batch sends it to a new
	// session instead (Nudge-R2-History).
	nudge := ""
	if !delegation.ReviewSessionNudged(runs, *prior) {
		nudge = reviewResumeNudge(prior.Interruption.Cause)
	} else if cause := prior.Interruption.Cause; cause == ReviewInterruptionUnengaged || cause == ReviewInterruptionNoFinal {
		// A session the nudge did not engage is not resumed again: the same
		// session would answer the same way (spec
		// pose-review-resumes-an-unengaged-session D2; batch round 25, N2).
		return DispatchPlan{}, fmt.Errorf("%w: run %s ended %s after its session was nudged; dispatch a new session for its scope", ErrNudgedSessionExhausted, prior.RunID, cause)
	}
	brief.Text = nudge + brief.Text
	origin, e := dispatchWorktreeIdentity(s.root)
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
	if cross, cerr := crossScopeContinuation(s.runs.reviewRunRecords, *prior); cerr != nil || cross {
		err := fmt.Errorf("pose: run %s continued the session of review group %s, which only the process running the group continues; review the scope again in a session of its own: pose delegate review %s --group %s --reason \"the group run was interrupted\"", prior.RunID, prior.Group, prior.Scope, prior.Group)
		// A proved cross-scope continuation is classified, so a batch seals
		// the scope again and reviews it in a group of its own (batch round
		// 23, R6BatchRecovery); a history that could not be read is not.
		if cerr == nil {
			err = fmt.Errorf("%w: %w", ErrCrossScopeContinuation, err)
		}
		return DispatchPlan{}, err
	}
	if e = s.origin(plan); e != nil {
		return DispatchPlan{}, e
	}
	existing, e := existingReviewContinuation(s.root, *prior, runs)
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
		existing, pending := awaitContinuationClaim(s.root, s.runs.ReadReviewRuns, ctx, *prior)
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
	count, spent, limit, total, e := delegation.AttemptContinuationBudget(runs, *prior, policy)
	if e != nil {
		return DispatchPlan{}, e
	}
	if count >= limit || spent >= total {
		return DispatchPlan{}, delegation.Refusal(DelegationReasonBudgetExhausted, fmt.Errorf("resume budget exhausted: %d resumes, %s wall-clock", count, spent))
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
	planImplementation(DelegationSettings{Root: s.root}, &plan, prior.Lead)
	plan.provenance, e = prepareRunProvenance(s.root, s.files, plan, policy)
	if e != nil {
		return DispatchPlan{}, e
	}
	plan.session, e = readReviewSession(s.root, prior.SessionDigest)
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
		if !ok || !exists || receipt.SchemaVersion != 1 || receipt.AttemptID != claim.AttemptID || next.AttemptID != claim.AttemptID || next.Continues() != id || receipt.RunDigest != digestBytes(raw) {
			losses = append(losses, "missing or conflicting continuation result "+id)
		}
	}
	children := map[string][]ReviewRun{}
	for _, r := range runs {
		if r.Resumes != "" && r.HandsOffFrom != "" {
			losses = append(losses, "invalid continuation chain "+r.RunID+": both a resume and a handoff")
		}
		if parentID := r.Continues(); parentID != "" {
			prior, ok := byID[parentID]
			_, claimed := claims[parentID]
			same := ok && claimed && r.AttemptID == prior.AttemptID && r.BundleDigest == prior.BundleDigest && r.BriefDigest == prior.BriefDigest && r.SealedCommit == prior.SealedCommit
			if r.Resumes != "" {
				// A resume continues the same agent and session, of a resumable stop.
				same = same && prior.Status == ReviewRunInterrupted && prior.Interruption != nil && prior.Interruption.Resumable && r.Adapter == prior.Adapter && r.TreeDigest == prior.TreeDigest
			} else {
				// A handoff continues another agent, of any stop short of a conclusion.
				same = same && delegation.Handoffable(prior) == "" && r.Adapter != prior.Adapter && r.HandoffDigest != "" && delegation.HandoffRenderers[r.HandoffRenderer] != nil && (prior.TreeDigest == "" || r.TreeDigest == prior.TreeDigest)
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
			if !ok || next.Continues() != id || next.Supersedes != child.RunID {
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
		if r.Continues() != "" {
			continued[r.Continues()] = r.RunID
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

// reviewDraftAttempted reports whether output carries a pose-draft block or
// an attempt at one, as ParseReviewDraft recognizes it: a message that only
// mentions the marker is no draft (batch round 26, N31).
func reviewDraftAttempted(output string) bool {
	draft, err := ParseReviewDraft(output)
	return draft != nil || err != nil
}
