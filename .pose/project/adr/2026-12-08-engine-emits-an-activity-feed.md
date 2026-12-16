# ADR: The engine emits an activity feed, apart from delivery identity

## Status
Proposed — 2026-12-08. Decided by the maintainer in conversation, after the trailer attribution was
made to follow HEAD (spec `pose-attribution-follows-head`); implemented by the specs listed under
Consequences.

## Context

Delivery identity — the change set a spec is sealed, reviewed and closed against — must be the
same in every clone of the same revision. Counting trailer commits of every ref made it depend on
whatever refs a clone held (backups, stale remotes, an open review batch), so it now follows HEAD.

That leaves a different need unanswered. A team's view of its work — the Harne8 board, any
dashboard, another developer — wants to know what is happening before it is integrated: a spec
started on a branch, a review batch running, a review concluded, an approval waiting for its close.
Today a consumer only learns of it when the change reaches the branch it watches, or by reading one
developer's working tree. Neither works for two developers on one project, and neither is the
engine's statement of what it did.

Widening the attribution again (all refs, or configured refs) would answer this by making identity
non-deterministic again. The two needs are different and get different mechanisms.

## Decision

1. **Identity stays on HEAD.** Sealing, reviewing, closing and indexing read the trailer commits of
   HEAD's history only. Nothing in this decision changes a change set.
2. **The engine records what it does as activity events.** Each state-changing operation — a spec
   transition, a seal, a dispatched or concluded review run, an interruption, a review batch
   prepared, run or finished, a close — appends one event (`pose.activity/v1`) to a local journal:
   event id, kind, project id, spec slug, branch, head commit, actor, occurred-at, and a small
   payload of identifiers and states. Events never carry transcripts, notes, findings text,
   credentials or file contents.
3. **Delivery to consumers is optional and never blocks an operation.** A project may declare
   sinks; the engine delivers the journal to them at least once, with the event id as the
   deduplication key, retrying later when a sink is down. Without a sink, the journal is only
   local and `pose activity` reads it.
4. **The actor is the project's choice.** By default an event names the executing agent or the Git
   user name, never an email; a project can choose a pseudonymous actor id.
5. **Consumers treat activity as signal, not truth.** The integrated state remains what the
   watched branch holds; activity says what is in flight, by whom and where, and can be stale or
   lost without making anything wrong.

## Consequences

- Specs `pose-activity-events-journal` (the event schema, the emitting operations and the local
  journal, `pose activity ls`) and `pose-activity-sink-delivery` (sinks, delivery, retry,
  `pose activity flush`).
- The Harne8 Conductor and board consume the feed (Harne8 ADR
  `2026-12-08-board-shows-in-flight-pose-activity`).
- A new optional configuration and a new local file; the journal is not committed.
- Activity can be forged by whoever holds a sink token: consumers authenticate the sender and show
  activity as reported, never as a delivery proof.

## Alternatives considered

- **All refs or configured refs in the attribution** — rejected: it makes delivery identity depend
  on the clone, which caused the contaminated indexes and refused closes this ADR starts from.
- **Consumers derive activity from pushed branches only** — kept as a complement (the Harne8 side
  reads pushed commits' trailers), but it misses everything not pushed and every engine-only event
  (a review concluded, a batch stopped at a usage limit).
- **Uploading working trees** — rejected: one owner per project, uncommitted content leaves the
  machine, and nothing says what the engine did.
