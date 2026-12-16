# ADR: History is judged for attribution only from a baseline commit

## Status
Proposed — 2026-12-06. Decided by the maintainer in conversation; implemented
by the spec `pose-history-attribution-baseline`, which supersedes the signed
manifest of `pose-retroactive-attribution-record`.

## Context

A commit that carries a `POSE-Spec:` trailer enters that spec's change set,
and every path it changes must be declared by the spec. Commits made before an
attribution rule matured, or before a project adopted POSE at its current
version, break this: a squash that cites several specs, or a trailer naming
the wrong slug, leaves paths no closed spec declares. `pose artifact-check
--strict`, `pose close` and `pose check` then fail on history nobody can edit.

The first remedy, a manifest signed with a maintainer's SSH key, made the
key's authority circular (the key was enrolled in the same repository change
that used it) and asked every project to manage keys and signatures for what
is, in every project, the same situation: history older than the rules.

Commits without a trailer were never the problem. They are attributed to no
spec, enter no change set and produce no `undeclared` finding. POSE must keep
it that way: commits made by people outside the POSE flow coexist with POSE
commits, and nothing refuses a commit for lacking a trailer.

## Decision

1. **A history baseline.** The artifact policy (`.pose/policy/artifacts.json`)
   may name one commit, `history_baseline`. A path change made by a commit
   that is the baseline or one of its ancestors is not judged for attribution:
   its `undeclared` finding becomes informational (`pre-baseline`), counted in
   the report. Changes made after the baseline are judged as before.
2. **Recorded at adoption.** `pose install` records the current `HEAD` when it
   installs into a repository with history; `pose update`, when it turns on a
   stricter attribution rule, offers to record it. A project may also record it
   by hand once.
3. **Never moved forward silently.** Once recorded, the baseline only moves
   through an answered action request (`pose action-request` with the
   maintainer's answer), whose id the policy names beside it. `pose check
   --strict` refuses a baseline that changed without one, a baseline that is
   not an ancestor of `HEAD`, and a baseline that moved backwards to hide
   nothing (moving it back is always allowed).
4. **Coexistence is a rule.** No gate refuses a commit for lacking a trailer.
   Only a commit that names a spec is judged, and only against that spec.
5. **The signed manifest is retired.** Its reader stays until the baseline
   covers the same history in pose-dist; then the manifest and its signature
   are removed.

## Consequences

- Projects that upgrade POSE get the same, keyless remedy for their history.
- Precision is lost for a spec whose change set straddles the baseline: its
  pre-baseline paths are not judged. That history cannot be corrected anyway.
- A wrong trailer after the baseline stays an error of its moment, corrected by
  declaring the path in the spec or recording why it stays out; it is never
  silenced in bulk.
- Moving the baseline forward costs an answered action request, which leaves a
  trace a reviewer can see.
