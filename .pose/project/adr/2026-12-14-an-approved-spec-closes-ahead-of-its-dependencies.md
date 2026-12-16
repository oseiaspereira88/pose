# ADR: An approved spec closes ahead of its dependencies

## Status
Proposed — 2026-12-14. Decided by the maintainer in conversation (direction "(a) + (b)");
implemented by spec `pose-approval-outlives-other-specs-changes`. It replaces the close rule
of `pose-settings-and-deferred-gates-mode` R6 ("`pose close` of a spec refuses while a local
spec dependency is not done, in every mode", decision of the maintainer, 2026-12-08).

## Context

In deferred mode a spec may start while a spec it depends on is still in progress; its
close then waits until that dependency is done. The wait was meant as the debt the early
start owes. In practice:

- The approved spec gains nothing from the wait. It closes later with the same bundle,
  review and approval it already had: once the dependency is done, nothing is checked that
  was not checked at the approval.
- The wait has a cost. While it waits, the spec stays in progress, so each batch review
  takes it up again, and any blocker in the last spec of a dependency chain holds every
  approved spec before it (`cache-family` → `path-resolver` → `relocation-journal`;
  `groups-fit` → `parallelism-follows` → `runs-groups`; `brief-20` → `brief-lists`).
- What the wait does give is a signal: the open dependency stays visible. That signal is
  worth keeping, and it is more useful when it points at the spec that owes the work.

The dependency is a planning fact (`pose_spec_readiness` answers "is this spec eligible to
start?"): in this flow the specs of one batch land together, in one branch and one push.
Closing the dependent spec first does not ship it alone.

## Decision

1. **An approved spec closes while its spec dependencies are in progress.** The close no
   longer waits for them, in any mode. A spec without an approval still cannot close, as
   before.
2. **The close records what it closed ahead of.** The closeout names each local spec
   dependency that was not done, with its status at the close.
3. **The signal moves to the dependency.** `pose check` warns, for each spec in progress
   that a done spec closed ahead of, which done specs wait for it. The warning goes away
   when the dependency is done.
4. **A dependency that ends without being done is an error.** When a dependency a done spec
   closed ahead of becomes `abandoned` or `superseded`, `pose check` reports the done spec:
   what it was built on did not land, and it has to be amended or followed up.
5. **Later changes belong to the dependency.** A commit under the dependency's trailer that
   touches files the closed spec declared is the dependency's change, reviewed in the
   dependency's review (see ADR `2026-12-14-an-approval-is-carried-over-the-changes-of-other-specs`).
   The closed spec's trailer is never used again.

## Consequences

- An approved spec is delivered at its approval, not at the end of its chain of
  dependencies, and is not reviewed again while it would have waited.
- `pose check` shows the dependency that the closed specs wait for, until it is done.
- A dependency that never lands is caught as an error, not lost.
- The rule of `pose-settings-and-deferred-gates-mode` R6 on close is replaced; its rule on
  start (deferred mode accepts in-progress spec dependencies) is unchanged.

## Alternatives considered

- **Keep the wait, with the approval kept stable.** It saves the review cost (ADR above)
  but still holds the delivery of an approved spec on a spec it did not write.
- **Remove the wait without a signal.** It loses the reminder the maintainer wants kept,
  and a dependency that never lands would go unnoticed.
