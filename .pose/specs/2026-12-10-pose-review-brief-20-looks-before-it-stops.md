---
slug: pose-review-brief-20-looks-before-it-stops
status: done
created_at: 2026-12-10
completed_at: 2026-12-14
supersedes:
depends_on: pose-review-brief-lists-judged-follow-ups
remediates:
priority: 2
components: pose-mcp
task_type: bugfix
surface: minimal
delivers: capability:review-brief-looks-before-it-stops
---

# Spec: The review brief says to look before stopping

## 1. Intent

### Goal

`review-brief/20` replaces the boundary "If something you need is missing, say what and stop" with
one that says to start by inspecting the repository, to stop only for what is missing after looking
for it, and that not having verified something is a reason to verify it.

### Business value

Asked why they declined a review without running a command, reviewers named this boundary as the
one their answer leaned on, and said nothing was actually missing. The old wording let a reviewer
stop before looking.

### Constraints

`/19` and earlier keep their text, so their sealed briefs verify.

### Non-goals

Other brief changes.

## 2. Requirements

- R1: The review brief at `/20` states the new boundary.
- R2: `/19` renders as it did.

## 3. Technical Plan

### Artifacts
- created: .pose/specs/2026-12-10-pose-review-brief-20-looks-before-it-stops.md
- modified: pose-mcp/internal/pose/review_brief.go
- modified: pose-mcp/internal/pose/testdata/review_brief_template_digests.json
- modified: pose-mcp/internal/pose/judged_follow_ups_test.go
- modified: pose-mcp/internal/pose/review_brief_test.go
- modified: pose-mcp/internal/pose/review_brief_conclusion_rules_test.go
- modified: pose-mcp/internal/pose/review_validate_sealed_test.go

### Delivery targets
- capability:review-brief-looks-before-it-stops module:pose-mcp profile:composed-capability entrypoint:pose-mcp/internal/pose/review_brief.go

## 4. Tasks

- [x] /20 with the new boundary; /19 kept (R1, R2)

## 5. Decisions
- D1: The boundary keeps "say what and stop" for what is really missing: an absent input is still
  not to be assumed.

## 6. Validation

### Strategy
Rendering test of both templates, the published digests golden, and a mutation of the new line.

### Requirement trace
- R1 [satisfied] test:TestTheBriefSaysToLookBeforeStopping
- R2 [satisfied] test:TestTheBriefSaysToLookBeforeStopping

## 7. Final Report

### Delivered scope

### Execution log
- 2026-12-10: the reviewers of three refused round-22 runs, asked why, quoted this boundary; the
  mutation of the new line fails the test.
- 2026-12-12: Round 28 TemplateComment20.

### Follow-ups
