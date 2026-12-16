---
slug: <feature-slug>
status: draft        # draft | in-progress | done | superseded | abandoned; blocked = operational wait, not terminal
created_at: <YYYY-MM-DD>
completed_at:        # stamped on the transition to status: done
supersedes:          # slug of the superseded spec (when applicable)
depends_on:          # prerequisites, inline list: other-spec, milestone:<roadmap>/<id>, roadmap:<slug>
remediates:          # optional explicit links: spec:slug@defect-fix, finding:rva-<16hex>/F1@revert (never inferred from depends_on)
priority:            # integer >= 0 (lower = higher priority); ordering preference, not a blocker
components:          # optional, inline comma-separated list: modules/components touched (e.g. mcp-server, cli) — used by pose_list_specs' `components` filter
task_type:           # optional: feature | bugfix | refactor — a key of taskTypes in .pose/governance/policy/dor.json; selects the sections the Definition of Ready requires (default: defaultTaskType)
surface:             # optional: minimal | standard | full (default) — minimal drops Tasks and derivable report sections; `pose specs facts <slug>` derives them
delivers:            # optional typed refs: surface:id, contract:id, capability:id, infrastructure:id, governance:id
---

# Spec: <feature-slug>

> Single POSE spec template. Fill the relevant sections; remove the ones that
> don't apply. Keep the order: Intent → Requirements → Technical Plan →
> Tasks → Decisions → Validation → Final Report.
>
> **Lifecycle:** update `status` as you go (`draft` → `in-progress` → `done`).
> On completion, run the closeout flow (skill `pose-spec-closeout`): set
> `status: done`, fill `completed_at` and disposition every follow-up.

---

## 1. Intent

### Goal
<!-- What this feature delivers, in one sentence. -->

### Business value
<!-- Why it is worth doing now. -->

### Constraints
<!-- Technical limits, deadlines, compliance. -->

### Non-goals
<!-- What is explicitly out of scope. -->

---

## 2. Requirements

> Definition of Ready (entry gate): before `status: in-progress`, functional
> requirements must have **acceptance criteria with stable IDs** (`- R<N>: ...`).
> Published IDs are never renumbered; a removed criterion is marked as
> withdrawn. Verify with `pose lint-spec <slug> --ready-check`.
>
> Optional EARS form: `- R1: When <trigger>, the <system> shall <behavior>.`
> Verify an opted-in spec with `pose lint-spec <slug> --ears`.

### Functional
- R1: 

### Non-functional
- 

### Security
- 

### Compatibility
- 

---

## 3. Technical Plan

### Affected areas
- 

### Artifacts
<!-- Declare exact project-relative source-tree paths: created, modified,
     renamed (old -> new), removed, or one `none: <reason>` entry. -->
- modified: path/to/file

### Delivery targets
<!-- When `delivers` is populated, declare the exact same refs here. Profiles
     and evidenceClass requirements come from validation-matrix.json. Leave the
     section empty when the spec delivers nothing typed. One line per target,
     for example: surface:example module:path/to/module profile:web-ui
     entrypoint:path/to/production-entrypoint (as a "- " list item). -->

### API/contract changes
- 

### Data/storage changes
- 

### Technical risks
- 

---

## 4. Tasks

### Planning
- [ ] Confirm intent
- [ ] Identify affected modules

### Implementation
- [ ] Implement incrementally

### Validation
- [ ] Run the mandatory checks

---

## 5. Decisions

> Optional section. Use it when the implementation involves trade-offs or
> alternatives. For a material basis, keep structured `Assumption A<N>` and
> `Decision D<N>` nodes in this section and run
> `pose lint-spec <slug> --design-check` (advisory).
> Only for a material premise, `Valid scope:` names the context it holds in and
> `Stale trigger: doc:<path>@<pin>` pins the content it was judged against; a
> change to that content projects a `premise-stale` judgment obligation. There is
> no calendar expiry, and trivial premises need neither field.
> Likewise, a material decision may add `Expected effect:` and `Falsifier check:
> check:<module>/<check>`; a failed indexed result of that check projects a
> reconsideration candidate, never a verdict. Small fixes need neither.

```markdown
### Assumption A1
- Claim: a material premise
- Status: unverified
- Evidence: contract:example
- Scope: version or bounded context
- Affects: R1

### Decision D1
- Basis: R1, A1
- Minimal option: keep the current flow
- Selected option: keep the current flow
- Rationale: concrete reason
- Consequences: durable effect
- Falsifier: condition that would invalidate the choice
```

### Decision <N>
- Date:
- Context:
- Options considered:
- Decision:
- Rationale:
- Consequences:

---

## 6. Validation

### Strategy
<!-- How the feature will be validated end to end. -->

### Deterministic checks

#### Test
- Command:
- Scope:
- Expected:

#### Lint
- Command:
- Scope:
- Expected:

#### Typecheck
- Command:
- Scope:
- Expected:

#### Build
- Command:
- Scope:
- Expected:

#### Security / Contract
- Command:
- Scope:
- Expected:

### Execution log
- Date:
- Environment:
- Notes:

### Results summary
- Successes:
- Failures:
- Warnings:

### Requirement trace
<!-- At closeout, one bullet per declared R-ID (spec pose-requirement-evidence-traceability):
- R<N> [satisfied] <verification case; structured refs: check:<name> test:<id> report:<file> commit:<sha>>
- R<N> [satisfied] surface:<id> evidence:integration check:<reachability-check>
- R<N> [deferred-integration: spec:<non-terminal-slug>] surface:<id>
- R<N> [waived: <reason>]
- R<N> [withdrawn: <reason>]
Missing or orphaned IDs fail `pose lint-spec --strict` on done specs. -->

### Known gaps
<!-- Temporary limitations, blocked checks, deferred validations. -->

---

## 7. Final Report

### Delivered scope
<!-- What was implemented and what was intentionally left out. -->

### Files and modules changed
- 

### Validation executed
- Command:
- Result:

### Residual risks
- 

### Follow-ups

<!--
One format, one bullet per follow-up:

  - [<disposition>] <what remains and why> (owner:@alias crit:low|medium|high review:YYYY-MM-DD)

The ownership group is required on [open] items and must be the LAST thing on
the bullet, in parentheses. The bullet may wrap onto indented lines. Ownership
written any other way — after a dash, mid-sentence, without parentheses — is
ignored: the item reads as unowned, with no criticality and no review date, and
never becomes overdue. `pose lint-spec` warns when it sees that.

Valid dispositions:
  [open]                  live backlog without a dedicated spec (needs the ownership group)
  [spawned: <slug>]       became/seeded a new spec
  [covered: <slug>]       already covered by another existing spec
  [duplicate: <slug>]     same follow-up already triaged in another spec
  [done]                  resolved directly, without a separate spec
  [wont-do: <reason>]     consciously discarded

When the spec is marked `status: done`, every follow-up MUST have a
disposition — `pose followups --open` aggregates the open ones.
-->

- [open] 
