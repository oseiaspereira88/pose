---
slug: pose-validate-scope-runs-critical-modules
status: done
created_at: 2026-11-30
completed_at: 2026-11-30
depends_on: pose-validate-carries-unchanged-checks
components: pose-mcp
task_type: bugfix
surface: standard
delivers: capability:validate-scope-runs-critical-modules
---

# Spec: Changed-scope selection always runs critical modules

## 1. Intent

### Goal

The changed-scope selection that `--changed-from` and `--carry` use always runs
a module whose criticality is `critical`, as it already does for `high`.

### Business value

The policy widening compared the criticality with `high` only, so a `critical`
module, which ranks above `high` in the review bands, could keep a stale
result when an input it reads but does not declare changed. Harne8's review of
its `--carry` adoption found it: its critical session bridge reads the Worker,
the site and an ignored checkout without declaring them.

### Constraints

Keep every other selection rule. The reason string keeps its form.

### Non-goals

Comparing inputs that live outside the repository's history.

## 2. Requirements

- R1: A module whose criticality is `high` or `critical`, in any letter case,
  is selected whatever changed. Each selected module records one reason, the
  first rule that selected it, as before: a module a change already selects
  keeps that reason, and one nothing else selects records
  `policy: criticality <level> always runs`.
- R2: The manual says so in both locales.

## 3. Technical Plan

### Artifacts
- modified: pose-mcp/internal/cli/validate_scope.go
- modified: pose-mcp/internal/cli/monorepo_recipes_test.go
- modified: POSE.md
- modified: locales/pt-BR/POSE.md
- modified: pose-mcp/internal/scaffold/dist/POSE.md
- modified: pose-mcp/internal/scaffold/dist/locales/pt-BR/POSE.md

### Delivery targets
- capability:validate-scope-runs-critical-modules module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/cli/validate.go

### API/contract changes
A changed-scope or carried run may now select more modules: every critical
one. It never selects fewer.

### Data/storage changes
None.

### Technical risks
A project with many critical modules gains less from `--carry`; that is the
answer the criticality declares.

## 4. Tasks
- [x] Widen the policy to `critical`, case-insensitively, with a test.

## 5. Decisions
- D2: The policy reason does not replace a reason a change already gave
  (review round 1). Rationale: a selection records the rule that selected the
  module first, for `high` as before this spec, and a changed file is the more
  specific explanation; R1 states it.
- D1: The level is compared case-insensitively, after trimming. Rationale: the
  metadata is hand-written and the review bands already fold case.

## 6. Validation

### Strategy
A recipe test where only a medium module's sibling changes and a critical
module has no edge to it; it fails with the earlier comparison.

### Requirement trace
- R1 [satisfied] test:TestRecipeCriticalModuleAlwaysIncluded, test:TestRecipeMixedLanguageSharedDependencyAlwaysIncluded, test:TestRecipeChangedCriticalModuleKeepsItsChangeReason
- R2 [satisfied] check:test

### Execution log
- 2026-11-30: `TestRecipeCriticalModuleAlwaysIncluded` fails with the `high`-only comparison and passes with the change, for `critical` and `Critical`; no other criticality comparison in the engine reads `high` alone.

- 2026-11-30: review round 1 (Codex gpt-6.2-sol) requested changes: R1 promised the policy reason whatever changed, while a selection records its first reason. R1 now states the first-reason rule (D2), a test covers a changed critical module, and the selector's comment names both levels.

## 7. Final Report

### Delivered scope
The changed-scope selection runs every `high` or `critical` module by policy, whatever letter case the metadata uses; the manual says so in both locales.

### Files and modules changed
`pose-mcp/internal/cli/validate_scope.go` and its recipe test; the manual in both locales and its embedded copies.

### Validation executed
The recipe test fails before the change and passes after it; the full matrix runs in the review round.

### Residual risks
None beyond the less frequent carry for projects with many critical modules.

### Follow-ups
- [open] Say in the manual, in both locales and their embedded copies, that the criticality is matched without regard to case and that a selected module records the first rule that selected it as its reason (review round 2). (owner:@pose-maintainers crit:low review:2026-12-14)
