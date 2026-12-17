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
7. Measure practical gains (complexity, clarity, coverage, maintenance).
8. Record residual risks and non-essential follow-ups.
9. In Contributor Mode, explain the opportunity and ask for explicit consent before staging a sanitized proposal with `pose contribute stage --type enhancement --title "<summary>"`. Show the draft and require separate authorization to submit.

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
