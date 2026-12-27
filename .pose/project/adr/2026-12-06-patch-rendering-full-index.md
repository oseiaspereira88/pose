# ADR: Patch digests name full objects, and published digests keep their rendering

## Status
Proposed — 2026-12-06. Decided by the maintainer in conversation after batch
review round 8 (`pose-index-streamed-budget-follows-history`, N1); implemented
by the spec `pose-patch-rendering-full-index`.

## Context

A trailer change set's identity is derived from its patch digest: the SHA-256
of `git show` for each of its commits, under a pinned rendering (`show/2`).
That rendering set `core.abbrev=auto`, and Git sizes an automatic
abbreviation from the number of objects in the repository. The same commit
therefore rendered differently as the repository grew: pose-dist now renders
9-character index lines where its published index used 8. A `pose index
--no-reuse` would give all 677 published change sets new identities, which
2,021 sealed review bundles and 526 done specs cite.

## Decision

1. **A new rendering, `show/3`.** Index lines carry full object names
   (`--full-index`); nothing in the rendering depends on the repository's
   size. Every digest computed from now on is `show/3`.
2. **Published digests keep their rendering.** A published trailer change
   set whose ordered commits are unchanged is kept with its recorded digest,
   rendering and identity, whether `show/2` or `show/3`. A set is never
   re-identified because the engine's rendering changed.
3. **`--no-reuse` checks `show/2` sets under `show/2`** (`pose index --verify` checks the published files against their recorded inputs and renders no patch). The set
   is rendered again the old way; when the bytes differ, its recorded digest
   and identity stand and the command reports the drift as the known limit
   of `show/2` (a warning, never a new identity). `show/3` sets are rendered
   again and compared as before. If a legacy patch cannot be read, the
   comparison continues through the remaining commits. Both commands
   report each unreadable commit as an unverified warning even with
   `--quiet`. The published digest and identity stand. Generation
   verification alone (`index --verify`) does not compare patches.
4. **A set whose commits change is computed fresh under `show/3`**, as any
   change of commits gave a new identity before.
5. Where a fresh read could differ from any recorded digest — a promisor
   clone, attributes outside the commit — no digest is reused, of either
   rendering. The reuse guard checks attribute paths through the operation's
   file view. It declines reuse if a user, system or common Git directory
   source is outside the root, even when absent. This includes symlink
   traversal. Git still renders fresh patches with the configured sources.
   The JSON findings identify the affected set in `path` as `spec:<slug>`
   and the cause in `code` as `patch-rendering-drift` or
   `patch-rendering-unverified`.

## Consequences

- Identities already cited by bundles, attestations and done specs do not
  move; no migration of closed history.
- `show/2` digests cannot be re-derived once the abbreviation grew; they are
  trusted as recorded, and the drift is visible.
- Explicit-range change sets (`git diff <base> <head>`) are a historical
  query, are never reused, and are not covered by this decision.

## Alternatives considered

- **Migrate everything to `--full-index` at once:** re-identifies every
  change set and re-pins bundles and attestations of done specs.
- **A fixed `core.abbrev`:** Git still lengthens an ambiguous prefix, so the
  rendering would still depend on the repository.
- **Defer:** leaves `--no-reuse` and `--verify` one repository growth away
  from re-identifying all history.
