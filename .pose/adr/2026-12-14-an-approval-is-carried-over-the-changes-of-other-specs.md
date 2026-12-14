# ADR: An approval is carried over the changes of other specs

## Status
Proposed — 2026-12-14. Decided by the maintainer in conversation (direction "(a) + (b)");
implemented by spec `pose-approval-outlives-other-specs-changes`.

## Context

A spec in progress whose review was approved waits for its close. While it waits, the batch
review reviews it again whenever its approval does not hold at the new batch head. In the
batch flow of 2026-12-10 to 2026-12-14 this was the dominant cost: approved specs were
reviewed again up to 15 times (`pose-review-batch-parallelism-follows-its-groups`: 15
approvals in 17 runs; `pose-instance-cache-family`: 14; `pose-instance-path-resolver`: 13;
`pose-review-batch-groups-fit-the-workers`: 11). Each review costs a full reviewer session
and comes back with new follow-ups on code already approved.

The engine already carries an approval when only other specs' commits moved since the seal
(spec `pose-review-approval-carries-over-other-scopes-changes` R1): the history walk proves
that every commit after the approval that touched the scope's paths carries another spec's
trailer. But before that walk, `approvalCarries` requires the prepared bundle to equal the
approved one field by field, the sealed plan included. The plan seals
`structure.input_digest` and `structure.subject_digest`: content digests of the scope's
files and of the range its change sets resolve to. Another spec's commit to a shared file
changes both, so the walk is never reached. In round 44, `pose-instance-path-resolver`,
`pose-review-batch-groups-fit-the-workers` and `pose-review-batch-parallelism-follows-its-groups`
were sealed again with scope, attribution, change sets, inputs, gates and contracts equal to
their approved bundles: only `plan.structure` differed. `groups-fit` lost its approval to
the single fix of another spec in `settings.go`.

## Decision

1. **The approval belongs to the change set the spec's own commits make.** A change made
   under another spec's trailer is that spec's responsibility: it is reviewed in that
   spec's review, and the validation of the batch head (the whole suite) guards the
   integration. It does not take away an approval of this spec.
2. **The carry compares the plan without its content-derived structure digests.** The
   structural facts the plan observed, the criteria, profiles, tools, components, judged
   follow-ups and every other sealed input still have to be equal. Whether the scope's own
   content moved is decided by the history walk, which already reads every commit since the
   approval and refuses a commit of the scope's own trailer or one without another known
   spec's trailer.
3. **A carry that is declined says why, in the batch's output.** Today the reason is kept
   only in the verification's warnings and the batch prints `sealed`. Each scope sealed
   again while it held an approval prints the reason its approval was not carried.

## Consequences

- An approved spec waiting for its close is reviewed again only when its own change set,
  sections, plan facts or governance moved, or when an unattributed commit touched its
  paths.
- The approval certifies the spec's change set, not the final tree. The integration of
  later changes by other specs is covered by their reviews and by the batch's validation.
- A structural fact another spec changes in a shared file (a new export, a moved
  entrypoint) no longer reopens this spec's review; it is that spec's mapping obligation.

## Alternatives considered

- **Keep the field-by-field equality.** It is the cost measured above, for changes this
  spec did not make.
- **Drop the structure from the plan.** It is sealed on purpose: a later detector change
  must not block an approved review. Only the carry's comparison leaves its digests out.
- **Review only the delta of each round.** Declined by the maintainer: a round reviews the
  whole spec.
