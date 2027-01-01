---
name: pose-bugfix
description: Use to correct an observable defect under POSE by reproducing the failure, isolating root cause, applying the smallest cohesive fix, covering regression, and recording systemic debt. Trigger keywords - bugfix, bug, defect, regression, hotfix, correction, root cause, fix.
when_to_use: The task corrects observable broken behavior rather than adding a feature. Use before editing code so reproduction, root-cause isolation, and regression coverage are explicit.
pose_schema_range: "2-2"
clients: agents-skills, mcp, claude-code
capabilities: read, spec-write, validate
---

# Skill: pose-bugfix

## Required reading

1. [AGENTS.md](../../../AGENTS.md).
2. [`.pose/governance/workflows/bugfix.md`](../../../.pose/governance/workflows/bugfix.md).
3. The affected module's nearest `AGENTS.md`, when present.
4. Cumulative rules returned by `pose suggest bugfix --path <affected-dir>`.

## Steps

See `operating-practices.json` in the instance rules. Use `spec-need` for scope, `measure-path` and `keep-indexes` for reproduction, then `fixture-identity` and `mutation-witness` for the regression test.

1. Reproduce the defect and record expected and actual observable output.
2. Search `.pose/knowledge/` for earlier incidents and handoffs in the same module; cite each one used as `knowledge:<slug>` in the spec, the form `pose knowledge-usage` counts.
3. Isolate root cause and map collateral impact.
4. Implement the smallest cohesive fix without parallel refactoring.
5. Add or update a regression test.
6. When governed by a spec, commit changes with a `POSE-Spec: <slug>` trailer in the commit message before running `pose artifact-check` and `pose close`. Before opening a new spec, run `pose suggest --changes` and follow its level: `reuse:<slug>` takes that spec's trailer and an execution-log entry, `closed:<slug>` takes no new spec and none of its trailer, `spec` or any judgment question answered yes opens one.
7. Run `pose validate --tolerant --module <affected-path> --report`.
8. Review your own work before the seal, or before leaving the spec to wait for its batch, and again after each correction a separate review asks for, unless `pose settings get review.self_review` says `off`. Commit, run `pose index` and `pose review self spec:<slug>`, answer every item with evidence, fix what is worth fixing now, validate and repeat until a pass over the whole spec finds nothing. Stop and show the person what is stuck when a finding returns after its fix, or when two passes in a row leave as many findings open. Add the record line to the spec's Execution log, with `session=same` when this session implemented the change, `new` when another did, or `unknown`. This prepares the separate review and never replaces it. Without a governing spec, make the same pass over the diff and record nothing.
9. Create a decision log with `pose new-knowledge decision-log <slug>` when root cause exposes systemic debt or a significant trade-off.
10. In Contributor Mode, explain the opportunity and ask for explicit consent before staging a sanitized proposal with `pose contribute stage --type bug --title "<summary>"`. Show the draft and require separate authorization to submit.

## Output requirements

- Root-cause description and correction approach.
- Surgical diff without unrelated changes.
- Regression-test evidence.
- Successful applicable validation evidence.
- Decision log under `.pose/knowledge/` when needed.
