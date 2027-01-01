# Workflow: Feature

## Objective

Deliver a production feature with clear scope, incremental implementation, and deterministic validation.

## Preconditions

- Make the business requirement and acceptance criteria explicit.
- Identify the affected directories.
- Map technical dependencies and initial risks.

## Execution checklist

See `operating-practices.json` in the instance rules. Scope the change with `spec-need`. Before measuring, use `measure-path` and `keep-indexes`. When writing tests, use `fixture-identity` and `mutation-witness`.

Before a diff exists, use AGENTS.md. With changes, use the preflight below. New or changed requirements, public contracts, architecture or security impact require a spec. For small adjustments, reuse an open spec. Mention a closed spec only in the commit body. For unrelated adjustments use a plain commit. In the last two cases skip spec-only steps including trailers and closeout. Still run applicable checks.

1. Resolve the selected project and task with `pose context --task <typed-or-qualified-artifact-ref> --json`; reuse its canonical authority and stop on ambiguity, unsupported metadata, stale binding or `transfer-in-progress`. Never infer an external task from a bare slug or checkout ancestry. For a new qualified authority, use `pose new-spec-qualified <slug> --task <xref> --expect-context <digest>`; older engines must reject this distinct verb before any write.
2. Map affected modules and read relevant local instructions.
3. Map impacted modules and run `pose assess discover --if-stale [--component <dir>]` to inspect metrics, LOCs, and debts of the module before editing.
4. Search `.pose/knowledge/` for relevant handoffs, notes, and decision logs; cite each consulted artifact in the spec as `knowledge:<slug>`. That exact form is what `pose knowledge-usage` counts — prose naming a file is invisible to it, so an artifact everyone reads can still look unused and expire on TTL.
5. Review or create the spec in its authority project; before creating one, run `pose suggest --changes` and follow its level: `reuse:<slug>` takes that spec's trailer and an execution-log entry, `closed:<slug>` takes no new spec and none of its trailer, `spec` or any judgment question answered yes opens one. Keep requirements at the source spec and use qualified references for coordinator composition.
6. Declare exact source-tree actions under `### Artifacts`; keep declaration separate from Git-observed evidence.
7. Plan small, reversible delivery increments.
8. Implement incrementally and validate each meaningful step.
9. Commit changes in the repository that owns the spec, with a `POSE-Spec: <slug>` trailer in the commit message (e.g. `POSE-Spec: <slug>`) to attribute file modifications to the spec's declared `### Artifacts`.
10. Run `pose artifact-check --spec <slug> --strict` against the attributed change set.
11. When the spec declares `delivers`, run validation to a structured result and require `pose surface-check --spec <slug> --strict`; build/unit alone never prove composition or reachability.
12. Run applicable deterministic checks: test, lint, typecheck, and build.
13. Review security, observability, and operational-documentation impact.
14. If touching inter-component contracts (Protobuf, Kafka, REST, MCP), run `pose assess integrate`.
15. Create a reusable handoff with `pose new-knowledge handoff <slug>` when another execution needs partial state, a pending decision, or a follow-up; link the spec through `source_refs`.
16. Summarize the result, residual risks, and next steps.
17. Review your own work before the seal, or before leaving the spec to wait for its batch, and again after each correction a separate review asks for, unless `pose settings get review.self_review` says `off`. Commit, run `pose index` and `pose review self spec:<slug>`, answer every item with evidence, fix what is worth fixing now, validate and repeat until a pass over the whole spec finds nothing. Stop and show the person what is stuck when a finding returns after its fix, or when two passes in a row leave as many findings open. Add the record line to the spec's Execution log, with `session=same` when this session implemented the change, `new` when another did, or `unknown`. This prepares the separate review and never replaces it. Without a governing spec, make the same pass over the diff and record nothing.
18. Run a separate review pass against the canonical authority. Use its local scope or qualified `xref:`; cross-project writes require an explicit `POSE_PROJECT_ROOTS` binding and the current `context_revision` as `--expect-context`.
19. Require `pose review verify <spec-ref>` (bundle mode) and `pose closeout-check <spec-ref>` before applying `pose close <spec-ref> [--expect-context <digest>]`; remediation that changes semantic or source inputs creates a superseding bundle.
20. Complete follow-up and changelog disposition (`pose followups --all` shows the cross-spec backlog and its collisions), run `pose assess discover --if-stale --update-state` to recalculate platform completeness; then pass `pose lint-spec <slug> --strict`.
21. In Contributor Mode, explain the opportunity and ask for explicit consent before staging a sanitized proposal with `pose contribute stage --type enhancement --title "<summary>"`. Show the draft and require separate authorization to submit.

## Required outputs

- Summarize changes by module and file.
- Attach commands and status for executed validation.
- Update specs and documentation when behavior changes.
- List residual risks with mitigation or a follow-up plan.

## Definition of done

- Meet all acceptance criteria with verifiable evidence.
- Preserve public contracts or document intentional changes.
- Pass every relevant deterministic check.
- Keep scope controlled and exclude unrelated refactors.
- Close the spec with a current approved review, `status: done`, `completed_at`, and dispositioned follow-ups.

## Planner mode

**Objective:** turn intent into an executable plan with controlled scope, explicit risks, and defined validation.

- **Focus:** understand the problem precisely; delimit modules and contracts; sequence verifiable increments; define deterministic checks early.
- **Anti-patterns:** omit constraints or dependencies; create a plan too large for incremental validation; ignore existing specs and workflows; assume risk is absent without evidence.
- **Handoff:** prioritize small steps, identify target files and boundaries, assign mandatory checks per step, and highlight residual implementation risks.

## Implementer mode

**Objective:** execute the plan through cohesive, production-safe changes with continuous validation.

- **Focus:** make the smallest high-impact changes; follow scope and local conventions; validate every relevant increment; communicate trade-offs and residual risks.
- **Anti-patterns:** expand scope with unsolicited refactors; change public contracts without specs or docs; accumulate large unvalidated changes; fix symptoms without investigating root cause.
- **Handoff:** summarize the diff and rationale, executed commands and results, limitations and follow-ups, and review-sensitive areas.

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
