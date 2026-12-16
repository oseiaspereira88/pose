---
slug: pose-residuals-after-2026-11-28
status: done
created_at: 2026-11-28
completed_at: 2026-11-29
supersedes:          # slug of the superseded spec (when applicable)
depends_on:          # prerequisites, inline list: other-spec, milestone:<roadmap>/<id>, roadmap:<slug>
remediates:          # optional explicit links: spec:slug@defect-fix, finding:rva-<16hex>/F1@revert (never inferred from depends_on)
priority: 3
components: pose-mcp
task_type: bugfix
surface: standard
delivers: capability:residuals-after-2026-11-28
---

# Spec: pose-residuals-after-2026-11-28

## 1. Intent

### Goal
Close what the three residual specs closed on 2026-11-27 and 2026-11-28 left open: the index reads below the repository top, the resume races inside the plans, and the remaining Markdown edges of the accepted-limits reader.

### Business value
`pose-validate-index-reads-residuals`, `pose-review-resume-residuals` and `pose-review-declared-limits-residuals` were approved with follow-ups in their Final Reports and attestations. All are low; each is a gap in a reader or a test, not a wrong answer on the paths this repository uses.

### Constraints
Each item keeps the behaviour its origin spec delivered; a fix that changes an answer states it as a decision.

### Non-goals
Reopening the decisions of the origin spec.

## 2. Requirements

### Functional
- R1: Index reads below the repository top: carry's exclusions and its `show <head>:<path>` reads are named from the root; an untracked file outside the root is listed; a changed spec whose file name has a space or a non-ASCII letter is a ready-transition candidate; a test names the root-prefix lookup; `report.go` no longer describes the removed note; the R1 trace of the origin cites a ready-transition test (origin `pose-validate-index-reads-residuals`, follow-ups and round 4 N1–N4).
- R2: Resume races: the claim-publication conflict is tested through `beforeContinuationClaim`; the plans' waits take the dispatch's context; a run with a random recorded runtime name is resumed end to end in a test; the handoff plan's pending branches are tested (origin `pose-review-resume-residuals`, follow-ups and round 3 N10–N11).
- R3: Accepted-limits Markdown edges: a heading with a stray `-->` or a comment closing on the next line refuses the section; a tab counts as indentation to the next multiple of four; a fence nested in a list item, opened at four spaces and closed at two, hides nothing; a fenced block indented under a limit is reported, not flattened into its text; an inline code span continued over lines is read as Markdown does (origin `pose-review-declared-limits-residuals`, follow-ups and round 3 N12–N15).
- R4: A spec's Known gaps and Residual risks name the follow-ups it leaves open (round 3, N16).

### Non-functional
Existing behaviour outside the stated requirements is unchanged.

### Security
No new input crosses a trust boundary without the existing confinement.

### Compatibility
Records and indexes written by earlier engines keep their meaning.

## 3. Technical Plan

### Affected areas
`pose-mcp`: `validate_carry.go`, `validate_scope.go`, `check.go`, `report.go`, `review_dispatch.go`, `review_run_continuity.go`, `delegation_handoff.go`, `accepted_limits.go`, and their tests.

### Artifacts
- created: .pose/specs/2026-11-28-pose-residuals-after-2026-11-28.md
- modified: .pose/specs/2026-11-27-pose-validate-index-reads-residuals.md
- modified: .pose/specs/2026-11-27-pose-review-resume-residuals.md
- modified: .pose/specs/2026-11-27-pose-review-declared-limits-residuals.md
- modified: pose-mcp/internal/cli/validate_carry.go
- modified: pose-mcp/internal/cli/validate_scope.go
- modified: pose-mcp/internal/cli/check.go
- modified: pose-mcp/internal/cli/report.go
- modified: pose-mcp/internal/cli/validate_index_residuals_test.go
- created: pose-mcp/internal/cli/residuals_after_1128_test.go
- modified: pose-mcp/internal/pose/accepted_limits.go
- created: pose-mcp/internal/pose/accepted_limits_edges_test.go
- modified: pose-mcp/internal/pose/accepted_limits_residuals_test.go
- modified: pose-mcp/internal/pose/accepted_limits_test.go
- created: .pose/adr/2026-11-29-accepted-limits-are-read-with-a-commonmark-parser.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: locales/pt-BR/POSE.md
- modified: POSE.md
- modified: pose-mcp/internal/pose/review_dispatch.go
- modified: pose-mcp/internal/pose/review_run_continuity.go
- modified: pose-mcp/internal/pose/delegation_handoff.go
- modified: pose-mcp/internal/pose/review_run_provenance_test.go
- created: pose-mcp/internal/pose/resume_residuals_after_1128_test.go

### Delivery targets
- capability:residuals-after-2026-11-28 module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/delegate.go

### Accepted limits
- L1: The module metadata read of carry (`scopeMetadataAt`) names its file from the root as the other carry reads do, but no test reads it below the repository top. Accepted because it is the same `<head>:./<rel>` form the tested read uses, and carry is refused below the top by reading.

### API/contract changes
`PlanReviewResumeContext` and `PlanReviewHandoffContext` take a context their wait for another continuation's claim ends with; the dispatch's replan passes its own. The accepted-limits section is read from the CommonMark syntax tree (D3, ADR `2026-11-29-accepted-limits-are-read-with-a-commonmark-parser`): a heading that reads as the section only with a comment or a marker taken out, or that opens with its first word and leaves a comment open, refuses it; a comment block whose text outside its comments reads as the section's heading is reported; a fenced block under a limit is reported.

### Data/storage changes
None.

### Technical risks
Where the line-based reader departed from Markdown the answer changes (D3); every spec file of this repository and of Harne8 (1000, 10 with limits) reads the same with both readers.

## 4. Tasks

### Planning
- [x] Confirm each requirement against the current engine before starting.

### Implementation
- [x] Implement each requirement with a test that fails before it.

### Validation
- [ ] `pose validate --carry` and `pose check --strict`.

## 5. Decisions
- D1: R4 is read as the origin finding states it (round 3, N16 of `pose-review-declared-limits-residuals`): that spec's Known gaps and Residual risks now name the follow-ups it left open. No engine check is added for every spec. Rationale: the finding is about one spec's report; a repository-wide rule would judge every closed spec and is a scope of its own.
- D2: A fence nested in a list item is read as a fence again, as the engine before `pose-review-declared-limits-residuals` did and as Markdown does (origin round 3, N14); with D3 it ends with its item. Rationale: refusing every limit because a comment opener sits in such a fence failed closed for the wrong reason.
- D3: The section is read from a CommonMark syntax tree (goldmark, already the engine's parser for association links), not by tracking comments, fences and code spans line by line; inside it the reading stays fail-closed on the tree. Rationale: round 1 showed the line-based fixes open new variants, one of which sealed a hidden section; the ADR records the alternatives. Changed answers: an inline comment opener with no closer is text, so the section after it is read (the origin's test for an open comment now opens it at the start of a line, where it is a comment block); a closer indented four columns does not close a top-level fence. A comment raw HTML leaves open hides the Markdown after it, so the origin's "second comment on a line", closed only by text the page escapes, now refuses its limits; and only an unindented `#` heading ends the section.

## 6. Validation

### Strategy
Each requirement gets a regression test shown failing before its code.

### Deterministic checks

#### Test
- Command: `go test ./...` (in `pose-mcp`), then `pose validate --carry`.

### Execution log
- 2026-11-29: R1: a lower root's untracked file outside it was not listed, a spec named with a space or an accent was dropped from the ready-transition candidates, and carry's exclusions and `show` reads were top-relative below the top; each test failed before its change. The root-prefix lookup's failure now has a test, and the report comment states the fixed note. The origin's R1 trace no longer cites a scope-selection test. R2: the plans' waits end with the dispatch's context (a cancelled plan returned after about 2 s before); the claim-publication conflict, the handoff plan's waiting branches and a run with an earlier engine's random runtime name are tested end to end through test hooks (`beforeContinuationClaim`, a new `beforeContinuationAwait`, and `reviewRuntimeSourceHook`). R3: the four reader edges, each failing its test with its change mutated out. R4 (D1): the origin's Known gaps and Residual risks. The origins' follow-ups are marked covered by this spec; their reviews stay approved (retained). One fixture that matched the exact listing arguments was updated for `-z`. The full `go test ./...` of `pose-mcp` passed.
- 2026-11-29: review round 1 (rrn-ca1438a37261e22c) requested changes. N1–N4 showed the line-based R3 fixes open new variants, one sealing a section hidden in a comment block, and that the test for a code span over two lines asserted it. D3: the section is read from goldmark's syntax tree; each of the reviewer's reproductions is a test case, as is a corrected code-span case. L2 is withdrawn: no list tracking remains. Both readers give the same answer on all 1000 spec files of this repository and Harne8; each guard of the new reader fails a test with it mutated out.
- 2026-11-29: review round 2 (rrn-4a8932e748516dda) requested changes. N1: the comment state is now followed across raw HTML pieces in document order, so a comment raw HTML leaves open hides the section and refuses the limits; the reviewer's six reproductions are tests, with an inline closer that reopens the page. N2: only an unindented `#` heading ends the section (setext and empty indented headings are reported). N3: the ADR names L1. N4: the manual in both locales and the ADR describe the reader; inline raw HTML in the section refuses it. N5: the shared-line check reads comment blocks only, and blocks with no source line are named by kind. N6: a section heading nested in another block is reported. The previous reader sealed the new cases (shown with it restored); each new guard fails a test mutated out.
- 2026-11-29: review round 3 (rrn-3e0cfda8d163613f) requested changes. N1: a heading ends the section only when its line is an ATX heading as written (one to six `#`, then a space or the end), so a setext heading whose first line starts with `#` is reported. N2: raw HTML in image alt text, which the page does not emit, changes no comment state. N3: a raw HTML tag on the section heading refuses it. N4: a block with no source line is named by its kind, and the heading message says what ends the section. Each case is a test that fails with its change mutated out.

### Results summary

### Requirement trace
- R1 [satisfied] test:TestAnUntrackedFileOutsideALowerRootIsListed, test:TestASpecNamedWithASpaceOrAnAccentIsAReadyCandidate, test:TestAFailedRootPrefixLookupFailsTheSelection, test:TestCarryReadsBelowTheTopFromTheRoot
- R2 [satisfied] test:TestThePlansWaitsEndWithTheirContext, test:TestTheHandoffPlansPendingBranches, test:TestARunWithARandomRuntimeNameIsResumed, test:TestAClaimPublicationConflictIsAnsweredByTheWinner
- R3 [satisfied] test:TestAcceptedLimitsMarkdownEdges, test:TestAcceptedLimitsResiduals
- R4 [satisfied] D1

### Known gaps
L1 above.

## 7. Final Report

### Delivered scope

### Files and modules changed

### Validation executed

### Residual risks

### Follow-ups
- [open] Word the refusals of a raw HTML tag on the section heading and of an empty unindented heading in the section by what they are, and say in the manual that an empty heading does not end the section (review round 4, N1). (owner:@pose-maintainers crit:low review:2026-12-29)
- [open] Read the section heading's text from the parsed inline nodes, so a tag inside a word or a '>' inside an attribute still refuses the section instead of hiding it (review round 4, N2). (owner:@pose-maintainers crit:low review:2026-12-29)
Origins: `pose-validate-index-reads-residuals`, `pose-review-resume-residuals`, `pose-review-declared-limits-residuals`.
