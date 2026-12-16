# ADR: The engine runs the review batch

## Status
Proposed — 2026-12-07. Decided by the maintainer in conversation after twelve batch review
rounds of pose-dist ran through the lead agent's own scripts; implemented by the specs listed
under Consequences.

## Context

In the deferred-gates mode, specs wait in progress and are reviewed as a batch at one batch head
(spec `pose-batch-review-checks-out-the-batch-head`). The engine offers the parts — `pose validate`,
`pose index`, `pose review bundle --seal`, `pose review groups`, `pose delegate review --group
--batch-head`, `pose review conclude`, `pose close`, `pose delegate resume` — and leaves their
order, and everything between them, to the agent. In pose-dist that order lived in the lead
agent's shell scripts, and every rule the scripts learned had cost one or more rounds:

- an approval not closed at once was superseded by the next batch's validation, and the spec went
  back into the queue;
- closing before the review records were committed was refused, and committing them under the
  spec's own trailer changed the spec's change set and made its delivery evidence stale;
- a batch prepared in a separate clone had to be brought back: a rebase rewrote pushed commits, a
  cherry-pick of the last commit left the sealed bundles and the batch head out of history;
- interrupted runs were abandoned for fresh rounds although they were resumable in their session;
- three groups in parallel reached the reviewer's usage limit early, and the groups kept
  dispatching members after it;
- the blocker rule and the confirmation round reached the reviewer only as a hand-written note.

Another agent — Codex leading, or a person — would not have these scripts and would repeat each
loss. The order is part of using POSE correctly, so it belongs to the engine.

## Decision

1. **`pose review batch` owns the batch lifecycle**, recorded in the common Git directory under `pose-batches/<id>.json`, shared by every worktree of the repository (originally drafted as `.pose/review-batches/<id>.json`; batch round 26, N802):
   - `prepare` validates once at the current HEAD, indexes, seals every in-progress scope still to
     review, skips scopes already approved, closed or held by a resumable interrupted run, and
     proposes groups; it commits each step with the batch's records, in the order the closeout
     gates need;
   - `run` resumes the batch's interrupted runs first, then dispatches the groups one at a time,
     records each completed run's conclusion, and closes each approved scope at once;
   - `status` says, per scope, reviewed, approved, closed, interrupted (with its reset) or still
     to review, and what runs next.
2. **The batch runs in the repository itself**, in a dedicated worktree on a batch branch, never in
   a clone: its commits are ordinary history and reach `main` by a fast-forward or a merge that
   rewrites nothing; the sealed bundles and the batch head are always in history.
3. **Closing is ordered by the engine**: review records are committed under the batch's trailer
   before a close; the close is committed under the spec's trailer only after its transition; a
   close that does not transition leaves nothing under the spec's trailer. `pose close` names
   uncommitted review records as such and, when asked, commits them first under the batch's
   trailer: an approval only closes a spec once it is in history.
4. **Reviewer quota is spent once**: a resumable interrupted run is resumed in its session before
   its scope is sealed again; a group stops at the first usage limit (spec
   `pose-review-group-stops-at-the-usage-limit`); groups run one at a time unless the policy says
   otherwise; a recorded reset can be overridden when the person says the agent is available again.
5. **The convergence rule is policy**: the review policy names what blocks (by default a high
   finding, or a medium that breaks a stated requirement or a public contract) and whether a round
   is a confirmation round (only a high finding or a regression of the latest fixes blocks); the
   brief carries both to the reviewer, and the draft check flags a low finding disposed as a
   blocker.

## Consequences

- Specs: `pose-review-batch-prepares-in-a-worktree`, `pose-review-batch-runs-and-closes`,
  `pose-close-orders-the-batch-records`, `pose-review-convergence-is-policy`,
  `pose-delegate-resume-overrides-a-stale-reset`.
- The lead agent's batch scripts are retired once `pose review batch` covers them, verified on a
  pose-dist batch.
- Out of scope, decided separately: whether change sets attribute only commits reachable from
  HEAD (spec `pose-attribution-follows-head`, held for the maintainer's decision).
- An approval still binds the evidence it sealed; keeping it across new evidence without a close
  would weaken what a review certifies, and is not part of this decision.

## Alternatives considered

- **Document the order in the skill only**: an agent may skip a step, and the losses above came
  from steps that looked optional.
- **Keep a separate clone**: isolates the batch, but every way back into the source either rewrites
  history or drops part of it.
- **Run groups in parallel by default**: faster wall time, but spends the reviewer's quota before
  the first results can show whether the batch converges.
