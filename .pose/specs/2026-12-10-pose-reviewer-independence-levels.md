---
slug: pose-reviewer-independence-levels
status: draft
created_at: 2026-12-10
completed_at:
supersedes:
depends_on:
remediates:
priority: 1
components: pose-mcp
task_type: feature
surface: minimal
adr: .pose/adr/2026-12-10-reviewer-independence-levels.md
---

# Spec: Reviewer independence has three levels, a floor and a default

## 1. Intent

### Goal

A delegated review is accepted at the level the project allows — another vendor, another model, or
another session — with the floor set by policy, the default by `pose settings`, a per-dispatch
opt-in to a stronger level, and the session level proved against the seal's session.

### Business value

Developers with one vendor, or whose second vendor fails, still get an accepted review; agents stop
treating another vendor as the only option; the session level is proved, not assumed.

### Constraints

The floor is part of the protected review baseline. No level below the floor approves. Session
identifiers are stored only as digests.

### Non-goals

Comparing against every implementing session (ADR alternative, rejected).

## 2. Requirements

- R1: `review.json` declares the floor per scope kind as `vendor`, `model` or `session`; existing
  values map (`different-actor` → `model`, `same-actor-separate-execution` → `session`), and
  `delegated_review` no longer raises a declared `session` floor.
- R2: `pose settings` holds the default level, refused below the floor; `pose delegate review` and
  `pose review batch run` take `--independence` that raises it, and refuse a weaker one.
- R3: Routing dispatches the default level first and descends one level at a time down to the
  floor, never below it.
- R4: A review run records the digest of its reviewer session; at the session level the approval is
  refused when that digest equals the seal's execution digest or the seal has none.
- R5: The attestation, closeout and brief state the achieved level.
- R6: The engine states the levels where an agent decides: `pose delegate agents --json` and
  `pose review bundle --explain` show the floor, the default and the level each agent reaches; an
  unavailable preferred reviewer yields a `next_action` naming the next level the floor allows, not
  only a wait or an action request.
- R7: The docs and skills say it the same way: `review-and-trust.md` gets a levels table (level,
  what differs, how it is proved, when to use it), the `pose-delegate` skill gets a "choose the
  level" step saying another vendor is preferred, not required, `POSE.md` lists `--independence`
  and the settings key, and the AGENTS.md template gets one contract line; a docs test fails when a
  shipped doc calls another vendor mandatory, and when the levels table differs from the levels
  the engine defines (one source of truth, so an agent never has to interpret).

## 3. Technical Plan

### Artifacts
- created: .pose/adr/2026-12-10-reviewer-independence-levels.md
- created: .pose/specs/2026-12-10-pose-reviewer-independence-levels.md

## 4. Tasks

- [ ] Floor in review.json and its mapping (R1)
- [ ] Default in pose settings and --independence (R2)
- [ ] Routing bounded by the floor (R3)
- [ ] Session digest on the run and the seal comparison (R4)
- [ ] Disclosure (R5)
- [ ] Levels in agents, explain and next_actions (R6)
- [ ] Docs, skill, POSE.md, AGENTS.md template and the docs test (R7)

## 5. Decisions
- D1: Only the sealing session is compared (ADR decision 5): pair review across sessions is allowed.

## 6. Validation

### Strategy
Unit tests per requirement, and a dispatch fixture per level with a mutation proof of each refusal.

### Requirement trace

Filled in as each requirement is implemented: TestReviewIndependenceFloor (R1), TestIndependenceDefaultAndOptIn (R2), TestRoutingStopsAtTheFloor (R3), TestSessionLevelIsProvedAgainstTheSeal (R4), TestAchievedLevelIsDisclosed (R5), TestAgentsShowTheLevels (R6), TestDocsDoNotMandateAnotherVendor (R7).

## 7. Final Report

### Delivered scope

### Execution log
- 2026-12-10: decisions from the maintainer — floor `model`, default `vendor` in pose-dist; only the
  sealing session is compared; no session trailer.

### Follow-ups
