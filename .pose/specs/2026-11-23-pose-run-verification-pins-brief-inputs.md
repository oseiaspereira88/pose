---
slug: pose-run-verification-pins-brief-inputs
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
delivers: capability:run-verification-pins-brief-inputs
---

# Spec: pose-run-verification-pins-brief-inputs

## 1. Intent

### Goal
Verify a delegated run's provenance against the brief inputs it was dispatched with, so records retained after the seal do not change the re-rendered brief and break verification of an approved run.

### Business value
Retaining the exhausted attempts of an earlier bundle after a later bundle was approved made `review verify` fail with `run provenance: brief/template/notes/transmitted bytes differ`, because the previous-round section of the re-rendered brief changed. The records had to be kept outside the repository.

### Constraints
A brief must still be bound to what the reviewer actually received; only inputs recorded at dispatch may stand in for a re-render.

### Non-goals
Changing round accounting.

## 2. Requirements

### Functional
- R1: The run record shall store, at dispatch, the brief inputs derived from the run ledger: the round snapshot, open findings included, each identified by the run that reported it and the id its draft gave it.
- R2: Verification, resume and handoff shall re-render the brief from the recorded inputs, not from the current ledger, and the run's draft shall be judged against them.
- R3: Retaining earlier bundles' runs after an approval shall leave `review verify` and `pose close` of the approved scope unchanged.
- R4: A regression test shall approve a scope, retain an older bundle's runs and verify the approval still holds.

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
- created: .pose/specs/2026-11-23-pose-run-verification-pins-brief-inputs.md
- modified: pose-mcp/internal/pose/review_rounds.go
- modified: pose-mcp/internal/pose/review_brief.go
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_run_provenance.go
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/delegation_handoff.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- created: pose-mcp/internal/pose/run_verification_pins_brief_inputs_test.go

### Delivery targets
- capability:run-verification-pins-brief-inputs module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/delegate.go

### Accepted limits
- L1: Resume and handoff re-render the prior run's brief from its recorded rounds too, but no test resumes or hands off a run after records were retained. Accepted because both call the same `renderPriorRunBrief` the verifier's path is proven through, and a retained record that changed their brief before only refused them.
- L2: A run briefed while earlier runs were kept apart was not asked about attempts that carry no finding, and its approval stands once they return, even when they renumber the findings it accounted for. Accepted because such attempts leave nothing to account for; a finding they carry, identified by its source run and origin id, is still open and still refuses the approval (D1).
- L3: The draft check at a run's completion applies D1 too, but no test retains records between a dispatch and its completion. Accepted because it calls the same `briefedRoundDraft` the verify tests prove.
- L4: Smoke scripts and adjudication questions are still read from the live spec on re-render. Accepted because they are not ledger inputs, this spec's failure came from the ledger, and a changed spec is a semantic input of the bundle; tracked as a follow-up.

### API/contract changes
A delegated review run record may carry `brief_round`: what its brief said about earlier rounds (number, previous run, bundle, commit and draft digest, unreadable drafts, open findings, each with `source` and `origin`). Verification, resume and handoff re-render the brief from it, and judge the draft against it; records without it keep the ledger. The open findings of the round snapshot are serialized with snake_case keys.

### Data/storage changes
`brief_round` in review run records (omitted for briefs whose template states no rounds). An engine that predates the field refuses such a run record by strict decoding, so it reads the run history as incomplete; the manual says so.

### Technical risks
A recorded round is not re-derived; its text is still bound by the brief digest and the planned wire digest the run's proof signs, so a changed record yields a brief that no longer matches.

## 4. Tasks

### Planning
- [x] Confirm the requirements against the current engine before starting.

### Implementation
- [x] Implement each requirement with a test that fails before it.

### Validation
- [ ] `pose validate --carry` and `pose check --strict`.

## 5. Decisions
- D1: The draft of a run is judged against the rounds its brief stated, not the rounds the ledger yields now, at completion and at verification; a finding open now that the brief did not list, identified by the run that reported it and the id its draft gave it, still refuses the approval. Positional ids (`R<round>-<id>`) do not identify a finding, because retained runs renumber the rounds. Rationale: the reviewer can only account for what it was sent, and retained attempts without findings change nothing to account for; a finding is the part the round protocol must not lose.

## 6. Validation

### Strategy
Each requirement gets a regression test shown failing before its code.

### Deterministic checks

#### Test
- Command: `go test ./...` (in `pose-mcp`), then `pose validate --carry`.

### Execution log
- 2026-11-29: reproduced with `TestRetainingAnEarlierBundlesRunsKeepsTheApproval`: an earlier bundle's run kept apart while the next bundle was approved, then brought back, made `VerifyReviewBundle` fail with `run provenance: brief/template/notes/transmitted bytes differ`. With the brief re-rendered from the recorded rounds, the same check refused next with `the run's draft is invalid for round 2`, the second place the live ledger was read; D1 settles it. Each guard (the pinned render, recording `brief_round`, judging the draft by it, and the unbriefed-finding refusal) fails its test with the guard mutated out. The full `go test ./...` of `pose-mcp` passed.
- 2026-11-29: review round 1 (rrn-c4da36d6d56d2a2b) requested changes. N1, N2: findings were compared by their positional id, which retained runs renumber; each open finding now carries the run that reported it and the id its draft gave it, and D1 compares those. `TestARetainedRunThatRenumbersABriefedFindingKeepsTheApproval` and `TestARetainedFindingWithABriefedIDIsStillUnbriefed` reproduce both and fail with the key reverted to the id or the source left unset. N3: L2 restated. N4: the completion draft check uses `briefedRoundDraft` too (L3). N5: R1 narrowed to the ledger inputs, the rest is L4 and a follow-up. N6: the manual in both locales. N7: `ReviewOpenFinding` has snake_case JSON tags.

### Results summary

### Requirement trace
- R1 [satisfied] test:TestRetainingAnEarlierBundlesRunsKeepsTheApproval
- R2 [satisfied] test:TestRetainingAnEarlierBundlesRunsKeepsTheApproval
- R3 [satisfied] test:TestRetainingAnEarlierBundlesRunsKeepsTheApproval, test:TestARetainedFindingTheRunWasNotBriefedWithStaysOpen, test:TestARetainedRunThatRenumbersABriefedFindingKeepsTheApproval, test:TestARetainedFindingWithABriefedIDIsStillUnbriefed
- R4 [satisfied] test:TestRetainingAnEarlierBundlesRunsKeepsTheApproval

### Known gaps

## 7. Final Report

### Delivered scope

### Files and modules changed

### Validation executed

### Residual risks

### Follow-ups
- [open] Record the smoke script and the adjudication questions a brief was rendered with, so a spec edit does not change a re-rendered brief (review round 1, N5). (owner:@pose-maintainers crit:low review:2026-12-29)
