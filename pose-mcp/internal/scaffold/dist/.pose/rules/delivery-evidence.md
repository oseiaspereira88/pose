# Rule: Delivery Evidence

## When to consult

Consult this guide when writing or reviewing any document that **claims delivery,
completion, or readiness**: status reports, handoffs, summaries, module READMEs,
current-state sections in specs or proposals, and messages that say something is complete.

## Required conventions

- Claim delivery only with attached, verifiable gate evidence: command and output
  (`pose validate`, `go test`, `tsc`, `vitest`) or a link to the corresponding POSE report.
- Use POSE lifecycle vocabulary: `draft`, `in-progress`, `done`, `blocked`,
  `superseded`, or `abandoned`. Do not invent labels such as `completed` or `100% COMPLETE`.
- Separate **implemented and verified** work from **planned or documented** work.
  A plan describes intent; do not present that intent as current reality.
- Reference the report or evidence that crossed the spec exit gate before using `done`.
- Convert relative dates to absolute dates and stamp the verification date.
- Declare exact source-tree artifact actions in the spec and reconcile them
  against an immutable Git change set before claiming delivery.
- Treat artifact declarations, Git observations and delivery verification as
  separate evidence; none proves the others by itself.
- For typed delivery targets, require a path from reconciled artifacts through
  a production entrypoint to current structured validation results. A surface
  requires reachability plus integration/e2e evidence; a composed capability
  requires integration evidence.
- Evidence answers for the component it ran in or for a component inside it: a
  module-wide run covers its subtree, but a result from a directory inside a
  component does not answer for the whole component. Coverage that rests only
  on a containing module is reported as `inferred-coverage` — name it as such.

## Blocking anti-patterns

- Claiming `100% COMPLETE` or production readiness without a green
  `pose validate --strict` for every affected module.
- Publishing contradictory delivery documents for the same scope; reconcile them first.
- Merging code with completion documentation before the applicable POSE checks pass.
- Mixing aspiration and verified state in one paragraph without clear labels.

## Minimum checks

- Run `pose check --strict` for structure and spec status enums.
- Run `pose validate --strict` for every module the document claims to deliver.
- Run `pose lint-spec` when the document is a spec.
- Run `pose artifact-check --strict` when the scope changes governed source-tree paths.
- Run `pose surface-check --strict` for specs with `delivers` and `pose
  roadmap-check --strict` before a roadmap claims completion.
- `pose assess discover --if-stale --update-state` when closing specs to update completeness metrics, technical debt, and reports under `.pose/project/assessments/` and `.pose/knowledge/state/`.

## Precedence in multi-domain conflicts

- Prefer verifiable check evidence over progress narratives when rules conflict.
- When pressured to claim completion without a gate, record the real state
  (`in-progress` or `blocked`) and the remaining exit conditions.

## Recurrence traceability

> Also apply: [.pose/governance/rules/_base-recurrence.md](_base-recurrence.md)
