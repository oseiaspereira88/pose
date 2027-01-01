# Workflow: Bugfix

## Objective

Fix the root cause with the smallest possible impact, regression coverage, and operational safety.

## Preconditions

- The failure is reproduced (or objective evidence of the defect is recorded).
- The bug scope and affected components are identified.
- There is a testable root-cause hypothesis.
- There is a validation plan that prevents regression.

## Execution checklist

See `operating-practices.json` in the instance rules. Use `spec-need` for scope, `measure-path` and `keep-indexes` for reproduction, then `fixture-identity` and `mutation-witness` for the regression test.

1. Reproduce the problem and define an observable failure mode.
2. **Consult `.pose/knowledge/`** for earlier incidents or handoffs in the same module or failure pattern; reuse an existing diagnosis when available and cite it in the spec as `knowledge:<slug>` — `pose knowledge-usage` counts that exact form, so an uncited artifact reads as unused and expires on TTL.
3. Isolate the root cause and map collateral impact.
4. Define the smallest safe fix and a rollback plan.
5. Implement the fix as a cohesive change, without parallel refactoring.
6. Add or adjust a regression test when applicable.
7. Run relevant deterministic checks (`test`, `lint`, `typecheck`, `build`).
8. Validate that the defect is gone and adjacent behavior is preserved.
9. When governed by a spec, commit changes to Git with a `POSE-Spec: <slug>` trailer in the commit message before running `pose artifact-check` and `pose close`. Before opening a new spec, run `pose suggest --changes` and follow its level: `reuse:<slug>` takes that spec's trailer and an execution-log entry, `closed:<slug>` takes no new spec and none of its trailer, `spec` or any judgment question answered yes opens one.
10. Review your own work before the seal, or before leaving the spec to wait for its batch, and again after each correction a separate review asks for, unless `pose settings get review.self_review` says `off`. Commit, run `pose index` and `pose review self spec:<slug>`, answer every item with evidence, fix what is worth fixing now, validate and repeat until a pass over the whole spec finds nothing. Stop and show the person what is stuck when a finding returns after its fix, or when two passes in a row leave as many findings open. Add the record line to the spec's Execution log, with `session=same` when this session implemented the change, `new` when another did, or `unknown`. This prepares the separate review and never replaces it. Without a governing spec, make the same pass over the diff and record nothing.
11. **Create a decision log** in `.pose/knowledge/` when the root cause reveals systemic debt or a trade-off with future impact (`pose new-knowledge decision-log <slug>`).
12. Record residual risks and post-fix monitoring.
13. In Contributor Mode, explain the opportunity and ask for explicit consent before staging a sanitized proposal with `pose contribute stage --type bug --title "<summary>"`. Show the draft and require separate authorization to submit.

## Required outputs

- Description of the defect, root cause, and fix approach.
- Evidence of regression coverage through a test or equivalent validation.
- Results of the executed checks.
- Residual risks, monitoring plan, and rollback plan when needed.

## Definition of done

- The defect no longer reproduces in the target scenario.
- Regression is covered by a suitable deterministic test or validation.
- No behavior outside the scope changed inadvertently.
- Relevant checks completed successfully.

## Execution — implementer mode

**Objective:** fix the root cause with minimal changes, without expanding scope.

- **Focus:** isolate the root cause before any fix; make a cohesive change without parallel refactoring; provide regression coverage before merge; clearly communicate the trade-off between a minimal fix and systemic prevention.
- **Anti-patterns:** fix a symptom without investigating the cause; mix a bugfix with an unrequested refactor; change a public contract to hide the defect; accumulate changes without validation checkpoints.
- **Handoff:** a surgical diff with rationale; executed regression test; residual risk and monitoring; review attention points, especially code near the fix.
