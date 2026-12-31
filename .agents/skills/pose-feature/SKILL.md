---
name: pose-feature
description: Use to implement a non-trivial feature under POSE when scope affects at least one module and requires a spec, incremental planning, deterministic validation, and cross-execution handoff. Trigger keywords - feature, implement, new functionality, scope change, new spec, behavior-preserving refactor.
when_to_use: The task adds or extends observable functionality rather than fixing a bug, editing docs, or reviewing. Use before coding to establish the spec, consult knowledge, plan increments, and select proportional validation.
pose_schema_range: "2-2"
clients: agents-skills, mcp, claude-code
capabilities: read, spec-write, validate
---

# Skill: pose-feature

## Before anything

Read `pose_project_state` (MCP tool) or run `pose state` — when the artifact exists
and is not stale, it answers "what is the current state of this project?" in one
call (specs/roadmaps, follow-ups, capabilities, decisions/knowledge, validation
evidence) instead of scanning the repo from scratch every session. When absent or
stale, go straight to the reading below — the artifact is additive, never blocking.

## Required reading

Before a diff exists, use AGENTS.md. With changes, use the preflight below. New or changed requirements, public contracts, architecture or security impact require a spec. For small adjustments, reuse an open spec. Mention a closed spec only in the commit body. For unrelated adjustments use a plain commit. In the last two cases skip spec-only steps including trailers and closeout. Still run applicable checks.

1. [AGENTS.md](../../../AGENTS.md).
2. [`.pose/governance/workflows/feature.md`](../../../.pose/governance/workflows/feature.md).
3. The affected module's nearest `AGENTS.md`, when present.
4. Cumulative rules returned by `pose suggest feature --path <affected-dir>`.

## Steps

See `operating-practices.json` in the instance rules. Scope the change with `spec-need`. Before measuring, use `measure-path` and `keep-indexes`. When writing tests, use `fixture-identity` and `mutation-witness`.

1. Resolve the task before creating or starting work: run `pose context --task <typed-or-qualified-artifact-ref> --json`. Reuse the canonical spec when it resolves; stop on ambiguity, unsupported metadata or `transfer-in-progress`. Do not infer an external task from a bare slug or matching checkout path. Before creating a spec, run `pose suggest --changes` and follow its level: `reuse:<slug>` takes that spec's trailer and an execution-log entry, `closed:<slug>` takes no new spec and none of its trailer, `spec` or any judgment question answered yes opens one. Use `pose new-spec <slug>` for a local draft. For a new cross-project authority, pass the exact `xref:<project>/spec:<slug>` and the fresh `context_revision` to `pose new-spec-qualified <slug> --task <xref> --expect-context <digest>`; the target must have an explicit `POSE_PROJECT_ROOTS` binding. The distinct verb makes pre-contract engines reject the operation. Keep requirements in the authority spec and link coordinator composition through qualified references.
2. Run `pose assess discover --if-stale [--component <dir>]` / `pose_component_discover` before modifying code; it reuses an assessment bound to the same committed content, engine and matrix, and refreshes a stale one.
3. Search `.pose/knowledge/` for related handoffs and decision logs; cite each one used as `knowledge:<slug>` in the spec, the form `pose knowledge-usage` counts.
4. Complete Intent, Requirements, Technical Plan, and Tasks before coding.
5. When a decision, approval, input, external operation or acceptance genuinely belongs to someone else, record it with `pose action open` instead of stopping the session or hiding it in a follow-up — but only when a different answer would materially change execution, scope, authority, risk acceptance, closeout or publication and no authorization already given covers it. Give it targets and the phases it restricts (`--effect closeout:block` when it does not stop implementation), keep working on what it does not restrict, and present the open requests together with `pose state --attention`. A cosmetic or reversible choice you can make within the authorized scope is not a request.
6. Implement incrementally, commit changes with a `POSE-Spec: <slug>` trailer in the commit message (e.g. `POSE-Spec: <slug>`) to attribute file modifications to the spec, and run `pose validate --strict --module <affected-path> --report`.
7. Record executed commands and results in Validation.
8. Review your own work before the seal, or before leaving the spec to wait for its batch, and again after each correction a separate review asks for, unless `pose settings get review.self_review` says `off`. Commit, run `pose index` and `pose review self spec:<slug>`, answer every item with evidence, fix what is worth fixing now, validate and repeat until a pass over the whole spec finds nothing. Stop and show the person what is stuck when a finding returns after its fix, or when two passes in a row leave as many findings open. Add the record line to the spec's Execution log, with `session=same` when this session implemented the change, `new` when another did, or `unknown`. This prepares the separate review and never replaces it. Without a governing spec, make the same pass over the diff and record nothing.
9. Create a handoff with `pose new-knowledge handoff <slug>` when another execution needs partial state, follow-ups, or owner transition.
10. Complete the Final Report with delivered scope and residual risk.
11. Use [pose-spec-closeout](../pose-spec-closeout/SKILL.md). When review bundles are enabled, seal the validated subject (`pose review bundle spec:<slug> --seal`), attach the independent attestation (`pose review auto-attest <bundle-id> --reviewer agent:<id>` to collect the mechanical half, then `pose review attest spec:<slug> ... --apply` to answer what it reports as pending) and require `pose review verify spec:<slug>` before closeout. Disposition follow-ups from `pose followups --all` and pass `pose lint-spec <slug> --strict`.
12. Run `pose assess discover --if-stale --update-state` upon delivery completion to refresh the metrics of the components the delivery changed.
13. In Contributor Mode, explain the opportunity and ask for explicit consent before staging a sanitized proposal with `pose contribute stage --type enhancement --title "<summary>"`. Show the draft and require separate authorization to submit.

## Output requirements

- Complete spec without required placeholders.
- Successful strict validation for affected modules.
- Closed frontmatter and dispositioned follow-ups.
- Successful strict spec lint.
- Handoff when reusable cross-execution context exists.

## Choose the next action

Use the existing scope and its adopted gates. For an authorized trivial
change run the applicable local check. Reproduce a regression and add a
focused test. For a contract change record compatibility and affected
callers in the relevant spec. Ask a material question only when authority
is missing. Give options and consequences. A decision alone changes no policy.

Use `pose state --attention --actor <role>` for literal matching or
`pose state --attention --holder <principal>` for configured action roles.
Check coverage, target and phase. Group related requests for reading,
keeping each ID and outcome. On return recheck digest, revision, subject,
actor, effects and current policy. Reuse sufficient authority. Remediate a
decline before proposing any material replacement. Require evidence for
external work. Use `pose action fulfil` only with an eligible independent
run and recorded conclusion. Report missing capability or legacy manual
closeout as a limitation. Never infer approval or bypass a gate.
