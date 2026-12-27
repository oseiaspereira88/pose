# ADR — Residual identity and material coverage

## Status

Accepted for local implementation of `pose-residual-material-coverage-and-identity`.

## Context

One file can contain several independent debts. One spec can contain identical
follow-ups owned by different people. Location alone cannot establish intent.

## Decision

Technical debt report v2 identifies a marker by its case-sensitive path, marker
and trimmed source line. Repeated matches receive snapshot suffixes and cannot
be covered automatically. Moving a unique line within its file preserves its
key. A rename or change of text needs a fresh declaration. The v1 short hash
remains available for lookup in legacy_id. No historical report is rewritten.

The first top-level dash list immediately under a level-three Debt commitments
heading can bind active or in-progress work to exact v2 IDs. A commitment is
backlog evidence only. A draft, component, path, prose or legacy ID can suggest
reconciliation. Losing source coverage keeps the report incomplete.

Follow-up identity v2 distinguishes occurrence_id (path, ordinal and text in
this snapshot) from tracked_id (spec slug and author-assigned key within the
project). Keep the key only for the same intention across edits or layout
changes. A new intention requires a new key. The author may declare a former
qualified key on rename. A single explicit claim on a retired key is direct
provenance. Any live source, cycle, conflicting claim or incomplete read
prevents alias resolution. The two indexes are linear in bullet count and
aliases are never followed transitively. Only the checked alias field can
be used for lookup. The former_id field retains even rejected declarations.

## Consequences

Obligations use the qualified tracked key when unique. Legacy obligations
retain their historical locator and text discriminator with an explicit
limitation. Attention groups the same obligation IDs. The optional residual
object versions this projection within the extensible v1 observation.
No reading operation migrates records, transfers ownership, proves delivery
or resolves work. Authors remain responsible for key continuity. There is
no registry that can detect reuse of a retired key across unrelated snapshots.
