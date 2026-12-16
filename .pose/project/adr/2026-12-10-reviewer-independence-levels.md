# ADR: Reviewer independence has three levels, a policy floor and a configurable default

## Status
Proposed — 2026-12-10. Decided by the maintainer in conversation; implemented by spec
`pose-reviewer-independence-levels`.

## Context

A delegated review is independent of the implementation in one of three ways, strongest first:
another vendor, another model of the same vendor, or the same model in another session. Another
session is weaker but real: the same model does not necessarily reach the same judgment twice, and a
developer without a second vendor, or whose second vendor fails, still needs a review.

The engine half supports this. `delegated_review: true` raises every plan to `different-actor`,
which accepts another vendor or another model, so the same-session level never approves even where
the policy declares it. `routing.on_unavailable` can still dispatch a same-model reviewer whose
approval is certain to be refused. And the check that the review execution is not the
implementation compares the implementation's execution with a run id, two identifiers in different
namespaces that always differ: nothing proves the reviewer's session is not the one that sealed.
Lead agents, reading only the vendor preference, also treated another vendor as the only valid
reviewer.

## Decision

1. **Three named levels**: `vendor` (another vendor), `model` (same vendor, another model) and
   `session` (same vendor and model, another session). Each is satisfied by itself and by any
   stronger level.
2. **The policy sets the floor** per scope kind (`review.json`), under the protected baseline: a
   review below the floor never approves. Harne8's pose-dist floor is `model`.
3. **`pose settings` sets the default** a developer's dispatches aim for, never below the floor;
   pose-dist's default is `vendor`. An agent may ask for a stronger level per dispatch
   (`--independence`), never a weaker one.
4. **Routing descends only to the floor.** A reviewer that cannot reach the floor is not
   dispatched; the fallback order is the default level, then each weaker level down to the floor.
5. **The session level is proved against the seal.** The review run records the digest of its
   reviewer session; the approval is refused when it equals the seal's execution digest, and when
   the seal recorded none. Only the sealing session counts: a model that implemented part of a spec
   in an earlier session may review what another model sealed in a later one (pair review). A
   resumed sealing session is the same session.
6. **The achieved level is disclosed** in the attestation and the closeout. The brief is rendered
   before the reviewer runs, when no level is achieved yet: it states the required floor, apart from
   the independence (spec R5, amended).

## Consequences

- No commit trailer is introduced: the seal already binds its session.
- Instances that declared `same-actor-separate-execution` with delegated review get the session
  level they declared, now proved; instances that need more raise their floor.
- The fallback when the preferred vendor is unavailable is explicit and recorded, not a refusal.

## Alternatives considered

- Compare against every implementing session, read from commit trailers: stricter, but it forbids
  pair review across sessions and needs a vendor-neutral trailer on every commit. Rejected by the
  maintainer as more restrictive than the risk warrants.
- Keep vendor difference mandatory: leaves developers with one vendor without delegated review.
