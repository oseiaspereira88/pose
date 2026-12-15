# ADR: An index commit carries POSE-Index, not a spec

## Status
Proposed — 2026-12-15. Decided by the maintainer in conversation ("POSE-Index sempre");
applied by spec `pose-index-commits-carry-pose-index`.

## Context

Three producers commit the regenerated index set: the index step of `pose publish`, the
index regeneration of a review batch and the index commit after a spec closes. Each one
carries a `POSE-Spec:` trailer, so each one is attributed to a spec as a change of it.

That attribution is wrong in two ways:

- When no spec is open, the operator has to borrow an unrelated open spec only to sign the
  commit. On 2026-12-15 every spec of the cycle was closed, and the closing publish was
  signed by `pose-batch-review-checks-out-the-batch-head`.
- The commit becomes part of that spec's change set. The batch regenerations, all signed
  by the batch trailer, made that spec's change set span 9,712 paths. The change set is
  recomputed on every publish, and it accounts for nearly all of the 80,000 to 157,000
  lines that `delivery-integrity.json` changed in each publish. The ordering of the
  generation itself is stable; only about 40 elements change between two publishes.

An index commit is derived data. It is reproduced from the tree it describes, and it
changes no requirement, code or decision of any spec.

## Decision

1. **Trailer.** A commit of the regenerated index set carries `POSE-Index: <generation-id>`,
   the id its own `generation.json` names, and no `POSE-Spec:` line. All three producers
   write it, and `pose publish` no longer needs `--spec` for the index commit. `--spec`
   still names the spec whose lint runs.
2. **Admission.** A `POSE-Index` commit may touch only the descriptor and the files the
   descriptor lists, in the index directory of the instance's layout. Anything else in the
   same commit is refused, and so is a commit that carries both trailers or names a
   generation its descriptor does not. Material files that sit in the same directory, such
   as the validation matrix and the module metadata, are not part of the set.
3. **Attribution.** A `POSE-Index` commit belongs to no change set and is not counted as an
   untrailed commit. An inadmissible one is a finding of `pose check`.
4. **History.** Index commits already made with `POSE-Spec:` stay as they are. Rewriting
   them would rewrite published history.

## Consequences

- Publishing never needs to borrow a spec, and a closed cycle publishes cleanly.
- A spec's change set holds only its own changes, so review packs stop carrying index churn.
- The trailer is typed. A forgotten `POSE-Spec:` still reads as untrailed and is still a
  finding. A `POSE-Index` commit cannot carry code, because admission checks every path.
- The audit of `POSE-Index` commits uses the same base as the trailer audit, the last
  release tag. A repository with no release tag is not audited. Every producer writes the
  trailer the same way, so this does not open a gap.
