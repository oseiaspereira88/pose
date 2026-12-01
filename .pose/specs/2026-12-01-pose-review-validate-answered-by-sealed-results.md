---
slug: pose-review-validate-answered-by-sealed-results
status: in-progress
created_at: 2026-12-01
completed_at:
depends_on:
components: pose-mcp
task_type: feature
surface: standard
delivers: capability:review-validate-answered-by-sealed-results
---

# Spec: A review answers `validate` with the sealed validation result

## 1. Intent

### Goal

A delegated review answers its `validate` tool with the sealed validation
result of the subject instead of running the matrix, and a disposition that
contradicts the result it cites is refused.

### Business value

The review sandbox cannot run the matrix: the Codex reviewer's sandbox is
read-only, has no writable Go build cache, denies loopback and Unix socket
listeners, and has no network. The brief said a required tool "must be run",
so reviewers ran `pose validate`, saw it fail, and requested changes although
the sealed matrix of the same subject passed. Twelve rounds of
`pose-signed-encodings-decode-strictly` and several of Harne8's adoption review
were spent this way; the maintainer chose to make the plan accept the sealed
result (2026-12-01).

### Constraints

A brief version never changes its text: the rule lives in a new template.
Runs briefed with an earlier template still verify.

### Non-goals

Giving the reviewer a sandbox that can run the matrix.

## 2. Requirements

- R1: The current review brief (`review-brief/12`) marks every `validate` tool as answered by the sealed validation result of its component and states, as a conclusion rule, that it is not run in the review, how it is disposed, and that a review that cannot run the matrix is not a finding.
- R2: The conclusion refuses a `validate` disposition that contradicts the sealed result it cites: `passed` citing a result that did not pass, `failed` citing one that passed.
- R3: The manual says so in both locales.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/pose/review_brief.go
- modified: pose-mcp/internal/pose/review_closeout.go
- modified: pose-mcp/internal/pose/review_brief_test.go
- modified: pose-mcp/internal/pose/review_brief_conclusion_rules_test.go
- modified: pose-mcp/internal/pose/testdata/review_brief_template_digests.json
- created: pose-mcp/internal/pose/review_validate_sealed_test.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md

### Delivery targets
- capability:review-validate-answered-by-sealed-results module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/review_brief.go

### API/contract changes
New review brief template `review-brief/12`; `review-brief/11` becomes an earlier template that still renders byte for byte. The conclusion preflight refuses a contradicting `validate` disposition.

### Data/storage changes
None. The review plan is unchanged: the rule keys on the tool id, so no plan digest moves.

### Technical risks
A reviewer can no longer record `validate` as `failed` while citing a passing sealed result; a real failure of the matrix is a failing sealed result, which the matrix records before the seal.

## 4. Tasks
- [x] Template `review-brief/12` with the tool annotation and rule (n); the preflight rule; tests; manual.

## 5. Decisions
- D1: The rule keys on the tool id `validate` and not on a new plan field. Rationale: a plan field would move the plan digest of every open scope; the validate tool is the one tool whose producer is the matrix the bundle seals.
- D2: Plan-level opt-in is not needed: the sealed result already carries each check's outcome, so the preflight compares the disposition with the outcome of the evidence it cites.

## 6. Validation

### Strategy
Each new test fails with its change removed; the brief golden of `/12` is recorded and `/11` keeps its digest.

### Requirement trace
- R1 [satisfied] test:TestTheBriefAnswersValidateWithTheSealedResult
- R2 [satisfied] test:TestValidateDispositionFollowsTheSealedResultItCites
- R3 [satisfied] check:test

### Execution log
- 2026-12-01: with the preflight call removed, the contradicting dispositions (failed citing a pass, passed citing a fail) are accepted and the test fails; with it, they are refused and the consistent ones pass. `review-brief/11` renders without rule (n) or the tool annotation, and its golden digest is unchanged; `/12`'s digest is recorded.

## 7. Final Report

### Delivered scope
Delegated reviews answer `validate` with the sealed validation result: the brief `review-brief/12` says so and the conclusion refuses a disposition that contradicts the result it cites.

### Files and modules changed
`pose-mcp/internal/pose` (brief, closeout preflight, tests, brief golden digests) and the manual in both locales with its embedded copies.

### Validation executed
Focused tests with and without each change; the full matrix in the review round.

### Residual risks
A reviewer may still raise a finding about the matrix in prose; rule (n) states it is not one, and the disposition rule makes a contradicting tool answer unrecordable.

### Follow-ups
