---
slug: pose-review-subject-includes-its-index
status: in-progress
created_at: 2026-11-23
completed_at:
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
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/delegation_handoff.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- created: pose-mcp/internal/pose/review_bundle_checkout_head_test.go
- modified: pose-mcp/internal/cli/review_closeout_test.go
- modified: pose-mcp/schemas/v1/review-bundle.schema.json

### Delivery targets
- capability:review-subject-includes-its-index module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/delegate.go

### API/contract changes
A review bundle subject may carry `checkout_head`: the commit its sealed checkout is made at, when every commit after `head` changes only derived administrative records. Runs record that commit as `sealed_commit`. It is advisory provenance, outside the bundle digest, as `head` is.

### Data/storage changes
`checkout_head` in sealed bundles (omitted when equal to `head`).

### Technical risks
A delegated run of a bundle sealed with a checkout head records that head as its sealed commit; verifiers compare with `CheckoutCommit`, so earlier bundles, without the field, keep comparing with `head`.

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
The sealed checkout follows the sealing head only across derived administrative records (the closed list of `IsAdministrativePath`), so the reviewed material is exactly the subject's: the materialization check leaves out only the administrative entries those commits changed. `checkout_head` stays out of the bundle digest, like `head`, so a later index commit changes no bundle identity; a reseal of the same content returns the bundle with the checkout head it recorded.

## 6. Validation

### Strategy
Each requirement gets a regression test shown failing before its code.

### Deterministic checks

#### Test
- Command: `go test ./...` (in `pose-mcp`), then `pose validate --carry`.

### Execution log
- 2026-11-28: `administrativeCheckoutHead` sets `checkout_head` when HEAD descends from the subject head across administrative records only; `ReviewBundle.CheckoutCommit` is what the dispatch checks out, records as its sealed commit and compares in resume, handoff and provenance; `materialEntriesAt` leaves those records out of the materialization check. `TestTheSealedCheckoutIncludesTheIndexAfterTheRecord` (record with the trailer, index without: checkout head, dispatch commit, the checkout attributes the record) and `TestOnlyAdministrativeCommitsMoveTheCheckoutHead` fail with each guard mutated out.

### Results summary
The full `pose-mcp` suite passes; the canonical result is refreshed with `pose validate --carry`.

### Requirement trace
- R1 [satisfied] test:TestTheSealedCheckoutIncludesTheIndexAfterTheRecord, test:TestOnlyAdministrativeCommitsMoveTheCheckoutHead
- R2 [satisfied] test:TestTheSealedCheckoutIncludesTheIndexAfterTheRecord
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
None.

### Follow-ups
None.
