---
slug: pose-review-subject-includes-its-index
status: done
created_at: 2026-11-23
completed_at: 2026-11-29
supersedes:
depends_on: 
remediates:
priority: 3
components: pose-mcp
task_type: bugfix
surface: standard
delivers: capability:review-subject-includes-its-index
---

# Spec: pose-review-subject-includes-its-index

## 1. Intent

### Goal
Let a review bundle's subject include the index commit that follows the last attributed commit, so the sealed checkout indexes the validation record it is reviewed against.

### Business value
Committing a validation record with a spec trailer and then the index leaves the subject at the record commit, whose tree still indexes the previous record. The sealed checkout then reports `no passed structured validation evidence is attributed to the review scope`. Every round of the last batch needed an extra binding commit after the index to work around it.

### Constraints
The subject still names exactly the attributed material. Only derived administrative records (the material-binding closed list) may follow the subject head into the sealed checkout.

### Non-goals
Changing change-set attribution or the material digest.

## 2. Requirements

### Functional
- R1: When the commits after the last attributed commit up to the sealing head change only administrative records, the seal shall materialize the sealed checkout at the sealing head and record both heads.
- R2: Evidence attribution in the sealed checkout shall read the index of that checkout, so a record committed with the trailer and indexed afterwards is attributed.
- R3: A non-administrative change after the last attributed commit shall keep today's behaviour.
- R4: A regression test shall seal after `record (trailer) → index (no trailer)` and find the record's evidence attributed.

### Non-functional
Existing behaviour outside the stated requirements is unchanged.

### Security
No new input crosses a trust boundary without the existing confinement.

### Compatibility
Records and indexes written by earlier engines keep their meaning.

## 3. Technical Plan

### Affected areas
`pose-mcp` (CLI and engine), the manual and its embedded copy.

### Artifacts
- created: .pose/specs/2026-11-23-pose-review-subject-includes-its-index.md
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/design_delta.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/delegation_handoff.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- created: pose-mcp/internal/pose/review_bundle_checkout_head_test.go
- modified: pose-mcp/internal/cli/review_closeout_test.go
- modified: pose-mcp/schemas/v1/review-bundle.schema.json
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md

### Delivery targets
- capability:review-subject-includes-its-index module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/delegate.go

### Accepted limits
- L1: The signed run-proof check and the handoff check compare with the checkout commit as the others do, but no test signs a proof or hands off a run of such a bundle, and the materialization filter is a defence no current path reaches. Accepted because the first needs a provenance policy and an issuer key the review fixture lacks, and the change there is the same one-line comparison the dispatch, resume and governance tests prove; the second can only leave out entries that are not material.

### API/contract changes
A review bundle subject may carry `checkout_head`: the commit its sealed checkout is made at, when its tree differs from `head`'s only in derived administrative records. Runs record that commit as `sealed_commit`. It is advisory provenance, outside the bundle digest and every digest the bundle match compares (the design delta's included), as `head` is.

### Data/storage changes
`checkout_head` in sealed bundles (omitted when equal to `head`).

### Technical risks
A delegated run of a bundle sealed with a checkout head records that head as its sealed commit; verifiers compare with `CheckoutCommit`, so earlier bundles, without the field, keep comparing with `head`. An engine that predates the field refuses such a bundle by strict decoding, which the manual states.

## 4. Tasks

### Planning
- [x] Confirm the requirements against the current engine before starting.

### Implementation
- [x] Implement each requirement with a test that fails before it.

### Validation
- [ ] `pose validate --carry` and `pose check --strict`.

## 5. Decisions

### Decision D1
- Basis: R1, R2
The sealed checkout follows the sealing head only across derived records: regular files (no link or gitlink on either side) at administrative paths that the review classifies as derived evidence or a derived index, never authored governance such as a review profile, the component map or the module metadata. The dispatch checks the head again where it uses it, since the value is not sealed. The materialization check leaves out only the entries those commits changed; as derived records are not subject entries, this is a defence that no current path reaches. `checkout_head` stays out of the bundle digest, like `head`, so a later index commit changes no bundle identity; a reseal of the same content returns the bundle with the checkout head it recorded.

## 6. Validation

### Strategy
Each requirement gets a regression test shown failing before its code.

### Deterministic checks

#### Test
- Command: `go test ./...` (in `pose-mcp`), then `pose validate --carry`.

### Execution log
- 2026-11-28: `administrativeCheckoutHead` sets `checkout_head` when HEAD descends from the subject head across administrative records only; `ReviewBundle.CheckoutCommit` is what the dispatch checks out, records as its sealed commit and compares in resume, handoff and provenance; `materialEntriesAt` leaves those records out of the materialization check. `TestTheSealedCheckoutIncludesTheIndexAfterTheRecord` (record with the trailer, index without: checkout head, dispatch commit, the checkout attributes the record) and `TestOnlyAdministrativeCommitsMoveTheCheckoutHead` fail with each guard mutated out.
- 2026-11-28: review round 1 (rrn-ef6fae4e7c67316a) requested changes. N1: changed entries are read with their modes (`git diff --raw`): a link or gitlink on either side is material. N2: only paths the review classifies as derived evidence or a derived index may follow the subject head; the component map, review profiles and module metadata are governance. N3: only the changed entries leave the materialization check. N4: the end-to-end test now dispatches, interrupts, resumes and checks the run still governs, all at the checkout head, and the dispatch, resume and governance comparisons fail it mutated back to the subject head; the package test adds a link, governance files, an off-line HEAD and an edited checkout head. N5: the manual in both locales. N6: `checkoutHeadRefusal` re-checks the head where the dispatch uses it. L1 states the two paths no test reaches.
- 2026-11-28: review round 2 (rrn-ddc663ff0884d1e6) requested changes. N7: the diff pins `diff.ignoreSubmodules=none` and `--ignore-submodules=none`; a gitlink that `.gitmodules` says to ignore, committed with an index file, no longer moves the head, and the test fails with the flags removed. N8: the package test adds a link replaced by a regular file (the old side's mode) and a derived path outside the administrative list, each failing its guard mutated out; L1 now also names the handoff comparison, and the earlier claim that every guard has a failing test is corrected here: the signed-proof and handoff comparisons and the materialization filter do not. N9: the manual says the two trees are compared and names review records among derived ones. N10 is a follow-up.
- 2026-11-28: review round 3 (rrn-c3719fe9be39c1b6) approved with follow-ups N11–N13, but `pose close` then refused: the design delta's input digest hashed the whole subject, `checkout_head` included, so committing the review records moved it and the sealed bundle no longer matched the prepared one. `canonicalDesignDeltaSubject` now clears it; the end-to-end test commits the sealed bundle and checks that it still represents the scope, and fails with the line removed. N12: the code comment and this API section now say the two trees are compared. Round 4 reviews the fix.

### Results summary
The full `pose-mcp` suite passes; the canonical result is refreshed with `pose validate --carry`.

### Requirement trace
- R1 [satisfied] test:TestTheSealedCheckoutIncludesTheIndexAfterTheRecord, test:TestOnlyAdministrativeCommitsMoveTheCheckoutHead
- R2 [satisfied] test:TestTheSealedCheckoutIncludesTheIndexAfterTheRecord, test:TestOnlyAdministrativeCommitsMoveTheCheckoutHead
- R3 [satisfied] test:TestOnlyAdministrativeCommitsMoveTheCheckoutHead
- R4 [satisfied] test:TestTheSealedCheckoutIncludesTheIndexAfterTheRecord

### Known gaps
None.

## 7. Final Report

### Delivered scope
A bundle sealed after a record and its index commit makes its sealed checkout at the index commit, so the checkout attributes the record it is reviewed against.

### Files and modules changed
`pose-mcp` review bundle, dispatch, resume, handoff and provenance, with their tests; the bundle schema.

### Validation executed
`go test ./...` in `pose-mcp`; `pose check --strict`; `pose validate --carry --json-out .pose/results/delivery-validation.json`.

### Residual risks
L1 above.

### Follow-ups
- [open] Name, as a bundle warning, the first path that kept the checkout head from following the sealing head (review round 2, N10). (owner:@pose-maintainers crit:low review:2026-12-28)
- [open] Test the handoff comparison with a bundle that has a checkout head, and cover the empty-diff condition (review round 3, N11, N12). (owner:@pose-maintainers crit:low review:2026-12-28)
