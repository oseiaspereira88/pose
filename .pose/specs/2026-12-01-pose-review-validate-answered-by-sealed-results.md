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

A delegated review answers its `validate` tool from the sealed evidence instead
of running the matrix, and does not count its inability to run the matrix as a
finding.

### Business value

The review sandbox cannot run the matrix: the Codex reviewer's sandbox is
read-only, has no writable Go build cache, denies loopback and Unix socket
listeners, and has no network. The brief said a required tool "must be run",
so reviewers ran `pose validate`, saw it fail, and requested changes although
the sealed matrix of the same subject passed. Twelve rounds of
`pose-signed-encodings-decode-strictly` and several of Harne8's adoption review
were spent this way; the maintainer chose to make the review accept the sealed
evidence (2026-12-01) and then to keep the change to the brief (D2).

### Constraints

A brief version never changes its text once published: the instructions live
in a new template. Runs briefed with an earlier template still verify.

### Non-goals

Sealing failing results, or any new conclusion rule; giving the reviewer a
sandbox that can run the matrix.

## 2. Requirements

- R1: The review brief, from `review-brief/15` on (the current one is `review-brief/17`), marks every `validate` tool as answered by the sealed evidence of its component and not run in the review, exempts it from the instruction to run each planned `pose` command and from rules (g) and (h), states as rule (n) that it is disposed as any tool from the sealed evidence and checked with draft-check on an approving draft, and how it is recorded when no disposition passes and that a review unable to run the matrix is not a finding, shows each tool's preconditions and missing producer coverage, and names the module of each sealed result.
- R2: `review-brief/11`, `/12` (in both texts rounds 1 and 2 were sent) `/13` and `/14` keep rendering byte for byte what runs were briefed with, and `/15` has a recorded golden digest.
- R3: The manual says so in both locales.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/pose/review_brief.go
- modified: pose-mcp/internal/pose/review_brief_test.go
- modified: pose-mcp/internal/pose/review_brief_conclusion_rules_test.go
- modified: pose-mcp/internal/pose/testdata/review_brief_template_digests.json
- created: pose-mcp/internal/pose/review_validate_sealed_test.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md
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
- created: pose-mcp/internal/pose/classless_validate_test.go
- modified: pose-mcp/internal/pose/review_brief_preflight_tie_test.go

The last twelve paths were changed by rounds 1 and 2 and restored to the code before this spec when it was reduced to the brief (D2): commits of this spec touch them, and their content at the end of the spec equals the base.

### Delivery targets
- capability:review-validate-answered-by-sealed-results module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/review_brief.go

### API/contract changes
New review brief template `review-brief/15`; `review-brief/11` to `/14` (briefed to rounds 1, 2, 4 and 5 of this spec) become earlier templates that still render byte for byte. No conclusion rule, bundle field or plan field changes.

### Data/storage changes
None.

### Technical risks
A reviewer can still request changes over the matrix in prose; the brief now says it is not a finding, and the sealed evidence is what the existing rules check.

- D-batch (revisão em lote de 2026-12-04, run rrn-2afcabb5abdb93ce): o template `review-brief/16` diz que só uma recusa do `draft-check` que nomeia a ferramenta `validate` conclui que a evidência dela falta (uma recusa por outro critério, ferramenta ou achado de rodada anterior não diz nada sobre ela), e que as respostas `not-used` e `deferred` que as regras permitem levam `rationale` e nenhuma `evidence`. O `/15` continua renderizando o que renderizava, para os runs já enviados com ele.

## 4. Tasks
- [x] Template `review-brief/15`: the validate tool annotation, the exception to the run-each-command line and to rule (g), rule (n); tests; golden digest; manual.

## 5. Decisions
- D1: The instruction keys on the tool id `validate`. Rationale: it is the one tool whose producer is the matrix the bundle seals, and no plan digest moves.
- D2: The spec is reduced to the brief (maintainer, 2026-12-01). Rationale: rounds 1 and 2 showed that sealing failing results and adding a validate conclusion rule reach the evidence collection (smoke results, unclassified checks, failure-only runs) and the sealed digest of existing bundles, which would void approvals of open scopes on unchanged material; that is a design of its own, listed as a follow-up.

- D3: The reduced brief is `review-brief/13`, and `/12` keeps the text rounds 1 and 2 were briefed with. Rationale: a brief version is immutable once a run was sent it (review round 3, which found the reduced text published under `/12` broke the round 2 proof); `/12` still renders its section of sealed validation failures, always empty since no bundle seals them.
- D4: `/12` was sent in two texts (round 1 before rule (g)'s exception and the failures section, round 2 after); the first renders as an internal variant `review-brief/12+round-1` that reports itself as `/12` and is tried only by digest, and each correction after a dispatched round takes a new version (`/14`). Rationale: verification re-renders by the recorded digest (review round 4); a version is immutable from the first run that received it, published or not.
- D5: Rule (n) stops restating which results cover a tool and defers to the rules every tool follows and to `pose review draft-check` on an approving draft. Rationale: rounds 4 and 5 each found the restated coverage (component, class, ancestor modules, unscoped tools, deferral conditions) narrower or wider than the engine's; draft-check of an approving draft applies the engine's own rule.

## 6. Validation

### Strategy
Each new test fails with its change removed; the brief golden of `/12` is recorded and `/11` keeps its digest.

### Requirement trace
- R1 [satisfied] test:TestTheBriefAnswersValidateWithTheSealedEvidence
- R2 [satisfied] test:TestEveryReviewBriefTemplateVersionRendersWhatItRenderedWhenItWasPublished
- R3 [satisfied] check:test

### Execution log
- 2026-12-04 (revisão em lote, rodada 3, revisor Sonnet 5.5, run rrn-294952cbf7358a98): S1 — o template corrente passa a ser `review-brief/17`, que volta a dizer, ao lado de uma ferramenta cujo componente nenhuma verificação da matriz cobre, que a matriz não declara verificação para ele; o `/16` continua renderizando como antes, com o mesmo digest dourado, para que os briefs selados com ele verifiquem (teste `TestTheCurrentBriefNamesMissingProducerCoverage`).
- 2026-12-04 (revisão em lote, run rrn-2afcabb5abdb93ce): 2 bloqueios (N1, N2), tratados no template `review-brief/16`, com digest golden novo e os anteriores intactos.
- 2026-12-01: with the preflight call removed, the contradicting dispositions (failed citing a pass, passed citing a fail) are accepted and the test fails; with it, they are refused and the consistent ones pass. `review-brief/11` renders without rule (n) or the tool annotation, and its golden digest is unchanged; `/12`'s digest is recorded.
- 2026-12-01: review round 1 (Codex gpt-6.2-sol) requested changes: a changes-requested conclusion and draft-check skipped the rule, the bundle dropped failing results, a class-less validate passed on a command, and the /12 brief still told the reviewer to run every command. Failures are sealed apart (D2); the rule runs at admission for every decision (D3); the prepared attestation answers a class-less validate with a sealed result; the brief lists the failures and exempts validate from rule (g) and the run-each-command line while keeping their text. With the admission and draft-check calls removed, the two request-for-changes tests fail. The whole `internal/pose` suite passes.
- 2026-12-01: the round 2 matrix failed in `internal/cli`: seven tests attested `validate` citing `validation:module`, a ref their bundles never sealed, which the class-less rule used to let pass. They now cite the sealed `unit:bundle-test` of their module; the domain-agreement test cites it on both sides.
- 2026-12-01: the next round 2 matrix failed the install journey: on a fresh install the sample service's `go test` fails, the onboarding spec's closeout printed `validate` as `passed`, and the rule refused it. The printed command and the prepared attestation now answer a component with a sealed failure as `failed` citing it, or `deferred` when the scope has no delivery target (the onboarding spec); the journey passes and so does the whole `pose-mcp` suite.
- 2026-12-01: the re-dispatched round 2 (the first was stopped by the provider's safety filter) found nine medium blockers in sealing failures and the admission rule. On the maintainer's decision (D2) the spec returns to the brief: the bundle field, the admission rule, the suggestion changes and the fixture edits they needed are reverted to the code before this spec; `/12` keeps the validate annotation, the two exceptions and rule (n), without the failures section and without promising refusals no rule makes.
- 2026-12-01: round 3 (Codex, changes-requested) found the reduced text published under `/12` broke the round 2 proof, and that rule (n) left the reviewer without the preconditions and producer coverage it sends to; lows on rule (h), the module of sealed results and the per-row assertion. The reduced brief moved to `/13` with all five addressed (D3); `/12` renders its published digest again, and rounds 1 and 2 conclude. Round 3 itself was briefed with text no version renders now, so its conclusion cannot be signed; its run files were moved out of the repository unrecorded, and its findings are this entry.
- 2026-12-01: round 4 (Codex, changes-requested, on `/13`) found round 1's proof still failing (it was sent an earlier `/12` text), and that rule (n) entered its fallback on a pass of any class, offered `not-used` on any missing producer and inferred a deferral from the scope's deliveries, which milestones never fill; lows on a recommended or review-complete `validate` and the golden fixture. Rounds 1 and 2 proofs verify again (D4); `/14` ties the pass to component and class, names the matrix's no-check declaration, defers on `review-complete` or on an unmet delivery target confirmed by draft-check, and keeps `not-used` for a recommended tool. The golden fixture without validate rows stays a follow-up.
- 2026-12-01: round 5 (Codex, changes-requested, on `/14`) verified every recorded rendering and found rule (n) excluded an unscoped tool's and an ancestor module's covering results, and pointed at draft-check without saying it confirms only on an approving draft; lows on the precedence of a `review-complete` deferral and the disposition of the fallback. `/15` (D5) disposes `validate` as any tool, checks it with draft-check on an approving draft, and records it `failed` with a rationale when nothing passes.
- 2026-12-08 — rodada 14 do lote, triada pelo mérito: o único achado espera, com o motivo abaixo.

## 7. Final Report

### Delivered scope
Delegated reviews are told, from `review-brief/15` on (currently `review-brief/17`), to answer `validate` from the sealed evidence and not to run the matrix, and that a review unable to run it has no finding in that.

### Files and modules changed
`pose-mcp/internal/pose/review_brief.go` with its tests and golden digests, and the manual in both locales with its embedded copies.

### Validation executed
The brief tests and the golden-digest test; the full matrix in the review round.

### Residual risks
The brief instructs; no rule refuses a reviewer who ignores it. The follow-up seals validation failures and checks validate answers against them.

### Follow-ups
- [open] Seal the required validation failures of a scope's modules apart from its evidence and hold new conclusions' `validate` answers to them, keeping smoke results out, preserving checks without an evidence class, sealing failure-only runs and keeping existing bundles' digests (review rounds 1 and 2; D2). (owner:@pose-maintainers crit:medium review:2026-12-31)
- [spawned: pose-review-brief-18-names-the-refusal-cause] Add a `validate` tool with preconditions and a no-check producer marker to the versioned brief golden fixture, so an edit to their annotations changes a recorded digest (review round 4). (owner:@pose-maintainers crit:low review:2026-12-31)
- [spawned: pose-review-brief-18-names-the-refusal-cause] A new brief version tells a disposition error and a citation error about the validate tool apart from unavailable evidence, so a reviewer records the tool failed only when its evidence is missing (batch round 14, validate-refusal-still-misdiagnosed-r6): waits because a brief version is bound into sealed reviews; it is issued with the next brief change, not alone. (owner:@pose-maintainers crit:low review:2027-01-31)
