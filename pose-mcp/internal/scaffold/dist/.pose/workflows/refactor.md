# Workflow: Refactor

## Objective

Improve internal structure and maintainability without changing observed functional behavior.

## Preconditions

- The refactor's technical motivation is documented.
- Scope is bounded by module and risk.
- Functional non-regression criteria are defined.
- A baseline of tests and checks is available.

## Execution checklist

1. Define the technical objective (readability, coupling, duplication, and so on).
2. Map scope boundaries and contracts that must remain intact.
3. Split the refactor into small, reviewable, reversible steps.
4. Make mechanical changes through cohesive commits and diffs; when governed by a spec, include a `POSE-Spec: <slug>` trailer in the commit message before running `pose artifact-check` and `pose close`. Before opening a new spec, run `pose suggest --changes` and follow its level: `reuse:<slug>` takes that spec's trailer and an execution-log entry, `closed:<slug>` takes no new spec and none of its trailer, `spec` or any judgment question answered yes opens one.
5. Ensure behavioral equivalence with automated tests.
6. Run relevant deterministic checks (`test`, `lint`, `typecheck`, `build`).
7. Review your own work before the seal, or before leaving the spec to wait for its batch, and again after each correction a separate review asks for, unless `pose settings get review.self_review` says `off`. Commit, run `pose index` and `pose review self spec:<slug>`, answer every item with evidence, fix what is worth fixing now, validate and repeat until a pass over the whole spec finds nothing. Stop and show the person what is stuck when a finding returns after its fix, or when two passes in a row leave as many findings open. Add the record line to the spec's Execution log, with `session=same` when this session implemented the change, `new` when another did, or `unknown`. This prepares the separate review and never replaces it. Without a governing spec, make the same pass over the diff and record nothing.
8. Measure practical gains (complexity, clarity, coverage, maintenance).
9. Record residual risks and non-essential follow-ups.
10. In Contributor Mode, explain the opportunity and ask for explicit consent before staging a sanitized proposal with `pose contribute stage --type enhancement --title "<summary>"`. Show the draft and require separate authorization to submit.

## Required outputs

- Description of the structural problem and the applied strategy.
- Evidence that behavior was preserved.
- Results of executed deterministic checks.
- List of achieved gains and future pending work.

## Definition of done

- Functional behavior remained equivalent.
- The refactor reduced technical debt in a verifiable way.
- Scope did not expand to unrelated changes.
- Relevant checks passed.
