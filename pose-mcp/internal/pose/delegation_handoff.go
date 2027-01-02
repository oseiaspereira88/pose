package pose

// Handing a stopped run off to another agent (spec pose-delegation-handoff).
// A handoff run is a continuation of the same attempt: it claims its
// predecessor exactly as a resume does, so a run is continued once, and it
// shares the attempt's continuation budget. Unlike a resume it runs another
// agent with a fresh session, and its brief is the predecessor's generated
// brief followed by a labelled section that carries what the stopped run left:
// its partial final message and the commands it ran with their exit status,
// each with its digest. The section is quoted, so a line of it is never read
// as the handoff run's own decision; only the handoff run concludes.

import (
	"github.com/harne8/pose-mcp/internal/delegation"

	"context"
	"errors"
	"fmt"

	"time"
)

// handoffSectionFor reads the predecessor's events and renders its section.
func handoffSectionFor(readEvents func(ReviewRun) ([]DelegationEvent, error), prior ReviewRun) string {
	events, err := readEvents(prior)
	return delegation.RenderHandoffSection(prior, events, err)
}

// recordedHandoffSection is the section run was sent, derived again from its
// predecessor's record with the renderer run recorded, or "" when no renderer
// of that version yields the digest run carries.
func recordedHandoffSection(readEvents func(ReviewRun) ([]DelegationEvent, error), run, prior ReviewRun) string {
	events, err := readEvents(prior)
	return delegation.HandoffSectionMatching(run, prior, events, err)
}

// PlanReviewHandoff plans the continuation of run id by agent, under the same
// attempt and its continuation budget (R1–R4).
func (s DispatchPlanner) PlanReviewHandoff(id, agent string) (DispatchPlan, error) {
	return s.PlanReviewHandoffContext(context.Background(), id, agent)
}

// PlanReviewHandoffContext is PlanReviewHandoff whose wait for another
// continuation's claim ends with ctx (spec pose-residuals-after-2026-11-28
// R2).
func (s DispatchPlanner) PlanReviewHandoffContext(ctx context.Context, id, agent string) (DispatchPlan, error) {
	runs, lost, e := s.runs.ReadReviewRuns("")
	if e != nil {
		return DispatchPlan{}, e
	}
	if len(lost) > 0 {
		return DispatchPlan{}, fmt.Errorf("handoff history incomplete: %v", lost)
	}
	var prior *ReviewRun
	for i := range runs {
		if runs[i].RunID == id {
			prior = &runs[i]
		}
	}
	if prior == nil {
		return DispatchPlan{}, fmt.Errorf("handoff predecessor not found")
	}
	if why := delegation.Handoffable(*prior); why != "" {
		return DispatchPlan{}, fmt.Errorf("pose: run %s cannot be handed off: %s", prior.RunID, why)
	}
	if prior.AttemptID == "" {
		return DispatchPlan{}, fmt.Errorf("pose: run %s was recorded before attempts existed and cannot be continued", prior.RunID)
	}
	if prior.Adapter == agent {
		return DispatchPlan{}, fmt.Errorf("pose: run %s already ran agent %s; resume it to continue the same agent", prior.RunID, agent)
	}
	if why := s.transcript(*prior); why != "" {
		return DispatchPlan{}, fmt.Errorf("handoff: %s", why)
	}
	if prior.Safety != nil && prior.Safety.Operation.Outcome != OutcomeCompleted {
		return DispatchPlan{}, fmt.Errorf("predecessor cleanup incomplete; refusing continuation beside possible orphan")
	}
	policy, _, e := s.reviewers(prior.Kind)
	if e != nil {
		return DispatchPlan{}, e
	}
	config, ok := policy.Adapters[agent]
	if !ok {
		return DispatchPlan{}, fmt.Errorf("pose: no agent %q can run this purpose", agent)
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
		return DispatchPlan{}, fmt.Errorf("handoff bundle or brief digest changed")
	}
	origin, e := dispatchWorktreeIdentity(s.root)
	if e != nil {
		return DispatchPlan{}, e
	}
	section := handoffSectionFor((DelegationActivity{Root: s.root}).ReadDelegationEvents, *prior)
	batchSection := reviewBatchSection(prior.CheckoutBasis, prior.SealedCommit, prior.BatchCommits, prior.BatchTouched, prior.BatchCommitsRange)
	handoffBrief := brief
	handoffBrief.Text = brief.Text + batchSection + section
	plan := DispatchPlan{Purpose: continuedPurpose(*prior), Label: prior.Label, Lead: prior.Lead, predecessor: prior, handoff: true, handoffSection: section, notes: prior.BriefNotes, Reason: prior.Reason,
		PolicyDigest: directoryDigestIn(s.files, InstancePath(s.root, "policy")), OriginWorktree: origin, Adapter: agent, Config: config,
		Brief: handoffBrief, Bundle: bundle, SealedCommit: prior.SealedCommit,
		checkoutBasis: prior.CheckoutBasis, batchCommits: prior.BatchCommits, batchTouched: prior.BatchTouched, batchRange: prior.BatchCommitsRange, batchSection: batchSection}
	continuationRound(&plan, *prior, true)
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
		if existing.HandsOffFrom != prior.RunID || existing.Adapter != agent {
			return DispatchPlan{}, fmt.Errorf("pose: run %s was already continued by run %s", prior.RunID, existing.RunID)
		}
		plan.Existing = existing
		return plan, nil
	}
	// A handoff runs in the attempt's runtime directory too (spec
	// pose-review-resume-keeps-the-sealed-checkout, review round 2, N6).
	if e = reviewRunRuntimeDirFree(runtimeSourceOf(*prior), "hand off"); e != nil {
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
			// Another continuation ended meanwhile: this agent's handoff is
			// the answer; anything else already continued the run (R1, N1).
			if existing.HandsOffFrom != prior.RunID || existing.Adapter != agent {
				return DispatchPlan{}, fmt.Errorf("pose: run %s was already continued by run %s", prior.RunID, existing.RunID)
			}
			plan.Existing = existing
			return plan, nil
		}
		return DispatchPlan{}, e
	}
	count, spent, limit, total, e := delegation.AttemptContinuationBudget(runs, *prior, policy)
	if e != nil {
		return DispatchPlan{}, e
	}
	if count >= limit || spent >= total {
		return DispatchPlan{}, delegation.Refusal(DelegationReasonBudgetExhausted, fmt.Errorf("pose: the attempt's continuation budget is spent: %d continuations, %s wall-clock", count, spent))
	}
	timeout := 60 * time.Minute
	if config.Timeout != "" {
		timeout, _ = time.ParseDuration(config.Timeout)
	}
	if total-spent < timeout {
		timeout = total - spent
	}
	plan.processTimeout = timeout
	planImplementation(DelegationSettings{Root: s.root}, &plan, prior.Lead)
	plan.provenance, e = prepareRunProvenance(s.root, s.files, plan, policy)
	if e != nil {
		return DispatchPlan{}, e
	}
	return plan, nil
}
