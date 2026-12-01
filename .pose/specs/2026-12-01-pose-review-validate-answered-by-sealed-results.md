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

- R1: The current review brief (`review-brief/12`) marks every `validate` tool as answered by the sealed validation results of its component, lists the sealed validation failures, keeps the run-each-command instruction and rule (g) for every other tool, and states, as rule (n), that `validate` is not run in the review, how it is disposed, and that a review that cannot run the matrix is not a finding.
- R2: A bundle seals, apart from its evidence, the required validation results of the scope's modules that did not pass; they support no criterion.
- R3: Whatever the decision, a new conclusion (draft-check, preflight and admission) refuses a `validate` disposition the sealed results do not support: `passed` must cite a passing sealed validation result of its component while no sealed failure of that component exists; `failed` must cite a sealed failure of its component; a command, the derived design evidence, another component's result or a missing ref answers neither. Attestations recorded before keep verifying.
- R4: The manual says so in both locales.
- R3: The manual says so in both locales.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/pose/review_brief.go
- modified: pose-mcp/internal/pose/review_closeout.go
- modified: pose-mcp/internal/pose/review_bundle.go
- modified: pose-mcp/internal/pose/review_draft_check.go
- modified: pose-mcp/internal/cli/closeout_plan.go
- modified: pose-mcp/internal/pose/review_bundle_test.go
- modified: pose-mcp/internal/cli/accepted_limits_lint_test.go
- modified: pose-mcp/internal/cli/review_attest_preflight_test.go
- modified: pose-mcp/internal/cli/review_attribution_cli_test.go
- modified: pose-mcp/internal/cli/milestone_closes_when_reached_test.go
- modified: pose-mcp/internal/cli/review_closeout_test.go
- modified: pose-mcp/internal/cli/review_assurance_cli_test.go
- modified: pose-mcp/internal/cli/review_domain_preflight_test.go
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
New review brief template `review-brief/12`; `review-brief/11` becomes an earlier template that still renders byte for byte. A bundle payload may carry `validation_failures` (omitted when there is none, so bundles without failures keep their digest form). A new conclusion refuses a `validate` disposition the sealed results do not support; the prepared attestation and the attest command a closeout plan prints answer a class-less `validate` tool with a sealed validation result of its component instead of its check name, and a component whose sealed validation failed with `failed` citing the failure, or `deferred` when the scope has no delivery target.

### Data/storage changes
The bundle payload's optional `validation_failures`. The review plan is unchanged: the rule keys on the tool id, so no plan digest moves.

### Technical risks
A reviewer can no longer record `validate` as `failed` while citing a passing sealed result; a real failure of the matrix is a failing sealed result, which the matrix records before the seal.

## 4. Tasks
- [x] Template `review-brief/12` with the tool annotation and rule (n); the preflight rule; tests; manual.

## 5. Decisions
- D1: The rule keys on the tool id `validate` and not on a new plan field. Rationale: a plan field would move the plan digest of every open scope; the validate tool is the one tool whose producer is the matrix the bundle seals.
- D2: Failures are sealed apart from the evidence (review round 1). Rationale: the bundle sealed only passing results, so a reviewer could not cite a real failure, and a passing check of a component with another failing one looked green; a separate field keeps a failure from ever supporting a criterion.
- D3: The rule is one of admission (draft-check, preflight, recording), for every decision, not of verification. Rationale: attestations recorded before it cite the derived design evidence or a check name for `validate`; verifying them by the new rule would turn closed scopes red. A bundle that seals no validation result at all is not held to it (a closed scope prepared over derived evidence).

## 6. Validation

### Strategy
Each new test fails with its change removed; the brief golden of `/12` is recorded and `/11` keeps its digest.

### Requirement trace
- R1 [satisfied] test:TestTheBriefAnswersValidateWithTheSealedResult
- R2 [satisfied] test:TestTheBundleSealsValidationFailuresApart
- R3 [satisfied] test:TestValidateDispositionFollowsTheSealedResults, test:TestARequestForChangesCannotOverturnTheSealedValidation, test:TestDraftCheckHoldsARequestForChangesToTheSealedValidation
- R4 [satisfied] check:test

### Execution log
- 2026-12-01: with the preflight call removed, the contradicting dispositions (failed citing a pass, passed citing a fail) are accepted and the test fails; with it, they are refused and the consistent ones pass. `review-brief/11` renders without rule (n) or the tool annotation, and its golden digest is unchanged; `/12`'s digest is recorded.
- 2026-12-01: review round 1 (Codex gpt-6.2-sol) requested changes: a changes-requested conclusion and draft-check skipped the rule, the bundle dropped failing results, a class-less validate passed on a command, and the /12 brief still told the reviewer to run every command. Failures are sealed apart (D2); the rule runs at admission for every decision (D3); the prepared attestation answers a class-less validate with a sealed result; the brief lists the failures and exempts validate from rule (g) and the run-each-command line while keeping their text. With the admission and draft-check calls removed, the two request-for-changes tests fail. The whole `internal/pose` suite passes.
- 2026-12-01: the round 2 matrix failed in `internal/cli`: seven tests attested `validate` citing `validation:module`, a ref their bundles never sealed, which the class-less rule used to let pass. They now cite the sealed `unit:bundle-test` of their module; the domain-agreement test cites it on both sides.
- 2026-12-01: the next round 2 matrix failed the install journey: on a fresh install the sample service's `go test` fails, the onboarding spec's closeout printed `validate` as `passed`, and the rule refused it. The printed command and the prepared attestation now answer a component with a sealed failure as `failed` citing it, or `deferred` when the scope has no delivery target (the onboarding spec); the journey passes and so does the whole `pose-mcp` suite.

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
